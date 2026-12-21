package geo

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"jmsproxy/internal/config"
	"jmsproxy/internal/model"
)

// discardLogger 返回丢弃输出的日志器。
func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// writeSuccess 将请求项全部以成功结果返回。
func writeSuccess(w http.ResponseWriter, req []queryItem) {
	out := make([]queryResult, 0, len(req))
	for _, it := range req {
		out = append(out, queryResult{Query: it.Query, Status: "success", Country: "Japan", City: "Tokyo"})
	}
	_ = json.NewEncoder(w).Encode(out)
}

// TestAnnotateSkipsDomain 验证仅标注 IP 字面量，域名跳过。
func TestAnnotateSkipsDomain(t *testing.T) {
	var got []queryItem
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req []queryItem
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("请求解析失败: %v", err)
		}
		got = append(got, req...)
		writeSuccess(w, req)
	}))
	defer srv.Close()

	ann := New(config.GeoIP{Endpoint: srv.URL, BatchSize: 10, CacheTTLHours: 168}, discardLogger())
	nodes := []*model.Node{{Name: "ip", Server: "203.0.113.10"}, {Name: "domain", Server: "example.com"}}
	ann.Annotate(context.Background(), nodes)

	if nodes[0].Geo == nil || nodes[0].Geo.Country != "Japan" || nodes[0].Geo.City != "Tokyo" {
		t.Fatalf("IP 节点应被标注: %+v", nodes[0].Geo)
	}
	if nodes[1].Geo != nil {
		t.Fatal("域名节点不应被标注")
	}
	if len(got) != 1 || got[0].Query != "203.0.113.10" {
		t.Fatalf("仅应查询 IP: %+v", got)
	}
}

// TestCacheAvoidsSecondRequest 验证成功结果命中缓存，不重复请求。
func TestCacheAvoidsSecondRequest(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		var req []queryItem
		_ = json.NewDecoder(r.Body).Decode(&req)
		writeSuccess(w, req)
	}))
	defer srv.Close()

	ann := New(config.GeoIP{Endpoint: srv.URL, BatchSize: 10, CacheTTLHours: 168}, discardLogger())
	first := []*model.Node{{Name: "a", Server: "203.0.113.11"}}
	ann.Annotate(context.Background(), first)
	second := []*model.Node{{Name: "b", Server: "203.0.113.11"}}
	ann.Annotate(context.Background(), second)

	if calls != 1 {
		t.Fatalf("第二次应命中缓存: calls=%d", calls)
	}
	if second[0].Geo == nil || second[0].Geo.Country != "Japan" {
		t.Fatal("缓存命中后仍应标注")
	}
}

// TestBatchSplit 验证按批量大小分批请求。
func TestBatchSplit(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		var req []queryItem
		_ = json.NewDecoder(r.Body).Decode(&req)
		writeSuccess(w, req)
	}))
	defer srv.Close()

	ann := New(config.GeoIP{Endpoint: srv.URL, BatchSize: 2, CacheTTLHours: 168}, discardLogger())
	nodes := []*model.Node{
		{Name: "1", Server: "198.51.100.1"},
		{Name: "2", Server: "198.51.100.2"},
		{Name: "3", Server: "198.51.100.3"},
		{Name: "4", Server: "198.51.100.4"},
		{Name: "5", Server: "198.51.100.5"},
	}
	ann.Annotate(context.Background(), nodes)

	if calls != 3 {
		t.Fatalf("5 个 IP 按批量 2 应为 3 次请求: calls=%d", calls)
	}
	for _, n := range nodes {
		if n.Geo == nil {
			t.Fatalf("节点应被标注: %s", n.Server)
		}
	}
}

// TestBatchFailureAborts 验证任一批失败则整轮不标注。
func TestBatchFailureAborts(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 {
			var req []queryItem
			_ = json.NewDecoder(r.Body).Decode(&req)
			writeSuccess(w, req)
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	ann := New(config.GeoIP{Endpoint: srv.URL, BatchSize: 1, CacheTTLHours: 168}, discardLogger())
	nodes := []*model.Node{
		{Name: "1", Server: "192.0.2.1"},
		{Name: "2", Server: "192.0.2.2"},
		{Name: "3", Server: "192.0.2.3"},
	}
	ann.Annotate(context.Background(), nodes)

	if calls != 2 {
		t.Fatalf("第二批失败后应停止: calls=%d", calls)
	}
	for _, n := range nodes {
		if n.Geo != nil {
			t.Fatalf("整轮失败不应标注: %s", n.Server)
		}
	}
}
