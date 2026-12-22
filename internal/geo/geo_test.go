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

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func writeSuccess(w http.ResponseWriter, req []queryItem) {
	out := make([]queryResult, 0, len(req))
	for _, it := range req {
		out = append(out, queryResult{Query: it.Query, Status: "success", Country: "Japan", City: "Tokyo"})
	}
	_ = json.NewEncoder(w).Encode(out)
}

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
	table := ann.Annotate(context.Background(), nodes)

	info, ok := table["203.0.113.10"]
	if !ok || info.Country != "Japan" || info.City != "Tokyo" {
		t.Fatalf("IP 地址应被标注: %+v", table)
	}
	if _, ok := table["example.com"]; ok {
		t.Fatal("域名不应被标注")
	}
	if len(got) != 1 || got[0].Query != "203.0.113.10" {
		t.Fatalf("仅应查询 IP: %+v", got)
	}
}

func TestIdentityIndexForDomain(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req []queryItem
		_ = json.NewDecoder(r.Body).Decode(&req)
		writeSuccess(w, req)
	}))
	defer srv.Close()

	ann := New(config.GeoIP{Endpoint: srv.URL, BatchSize: 10, CacheTTLHours: 168}, discardLogger())
	nodes := []*model.Node{
		{Name: "JMS@c50s1.example.com:443", Server: "203.0.113.20"},
		{Name: "JMS@c50s1.example.com:443", Server: "c50s1.example.com"},
	}
	table := ann.Annotate(context.Background(), nodes)
	if info, ok := table["c50s1"]; !ok || info.Country != "Japan" {
		t.Fatalf("应按服务标识建立索引: %+v", table)
	}
}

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
	table := ann.Annotate(context.Background(), second)

	if calls != 1 {
		t.Fatalf("第二次应命中缓存: calls=%d", calls)
	}
	if info, ok := table["203.0.113.11"]; !ok || info.Country != "Japan" {
		t.Fatal("缓存命中后仍应返回地理信息")
	}
}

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
	table := ann.Annotate(context.Background(), nodes)

	if calls != 3 {
		t.Fatalf("5 个 IP 按批量 2 应为 3 次请求: calls=%d", calls)
	}
	if len(table) != 5 {
		t.Fatalf("应返回 5 条地理信息: %+v", table)
	}
}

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
	table := ann.Annotate(context.Background(), nodes)

	if calls != 2 {
		t.Fatalf("第二批失败后应停止: calls=%d", calls)
	}
	if table != nil {
		t.Fatalf("整轮失败应返回 nil: %+v", table)
	}
}
