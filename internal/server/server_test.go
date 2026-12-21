package server

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"jmsproxy/internal/model"
	"jmsproxy/internal/plugin"
	"jmsproxy/internal/state"
)

// giB 为 1GiB 字节数，供用量测试使用。
const giB = 1024 * 1024 * 1024

// fixedNow 返回固定的测试时刻（2026-06-15 10:00:00 UTC）。
func fixedNow() time.Time {
	return time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
}

// appendSuffix 返回给首节点名称追加后缀的插件逻辑。
func appendSuffix(suffix string) func(plugin.Context, []*model.Node) ([]*model.Node, error) {
	return func(_ plugin.Context, in []*model.Node) ([]*model.Node, error) {
		if len(in) > 0 {
			in[0].Name += suffix
		}
		return in, nil
	}
}

// TestNodesErrorOrder 校验 /nodes 的错误判定顺序。
func TestNodesErrorOrder(t *testing.T) {
	now := fixedNow()
	table := fakeTable{tag: "tag1", hit: true}
	store := newFakeStore()

	cases := []struct {
		name   string
		target string
		want   int
	}{
		{"protocol缺失", "/nodes?etag=e", http.StatusNotFound},
		{"protocol非法", "/nodes?protocol=http&etag=e", http.StatusNotFound},
		{"etag缺失", "/nodes?protocol=v2ray", http.StatusBadRequest},
		{"etag为空", "/nodes?protocol=v2ray&etag=", http.StatusBadRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := doNodes(newHandler(store, nil, table, now), c.target)
			if rec.Code != c.want {
				t.Fatalf("%s 期望状态 %d，实际 %d", c.name, c.want, rec.Code)
			}
		})
	}

	t.Run("映射未命中", func(t *testing.T) {
		rec := doNodes(newHandler(store, nil, fakeTable{hit: false}, now), "/nodes?protocol=v2ray&etag=e")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("期望 404，实际 %d", rec.Code)
		}
	})

	t.Run("状态缺失", func(t *testing.T) {
		rec := doNodes(newHandler(store, nil, table, now), "/nodes?protocol=v2ray&etag=e")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("期望 404，实际 %d", rec.Code)
		}
	})

	t.Run("节点为空", func(t *testing.T) {
		s := newFakeStore()
		s.set("tag1", model.FormatV2Ray, &state.Snapshot{Nodes: nil})
		rec := doNodes(newHandler(s, nil, table, now), "/nodes?protocol=v2ray&etag=e")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("期望 404，实际 %d", rec.Code)
		}
	})
}

// TestNodesSuccessOutput 校验成功路径与 text/plain 输出。
func TestNodesSuccessOutput(t *testing.T) {
	store := newFakeStore()
	store.set("tag1", model.FormatV2Ray, &state.Snapshot{Nodes: sampleNodes()})
	store.set("tag1", model.FormatClash, &state.Snapshot{Nodes: sampleNodes()})
	h := newHandler(store, nil, fakeTable{tag: "tag1", hit: true}, fixedNow())

	rec := doNodes(h, "/nodes?protocol=v2ray&etag=e")
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/plain" {
		t.Fatalf("期望 text/plain，实际 %q", ct)
	}
	if body := rec.Body.String(); body != "V2RAY:n1,n2" {
		t.Fatalf("v2ray 输出不符: %q", body)
	}

	rec = doNodes(h, "/nodes?protocol=clash&etag=e")
	if body := rec.Body.String(); body != "CLASH:n1,n2" {
		t.Fatalf("clash 输出不符: %q", body)
	}
}

// TestEnhanceOffSkipsPluginsAndUsage 校验未开启 enhance 时不执行插件与用量节点。
func TestEnhanceOffSkipsPluginsAndUsage(t *testing.T) {
	store := newFakeStore()
	usage := &model.Usage{UsedBytes: 4 * giB, TotalBytes: 10 * giB, ResetDay: 20}
	store.set("tag1", model.FormatV2Ray, &state.Snapshot{Nodes: sampleNodes(), Usage: usage})
	p := &fakePlugin{name: "p1"}
	h := newHandler(store, []plugin.Plugin{p}, fakeTable{tag: "tag1", hit: true}, fixedNow())

	rec := doNodes(h, "/nodes?protocol=v2ray&etag=e")
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", rec.Code)
	}
	if p.calls != 0 {
		t.Fatalf("未开启 enhance 不应调用插件，实际 %d 次", p.calls)
	}
	if strings.Contains(rec.Body.String(), "当前已经使用") {
		t.Fatalf("未开启 enhance 不应追加用量节点: %q", rec.Body.String())
	}
}

// TestEnhanceAppendsUsageNode 校验开启 enhance 时用量节点名称与追加位置。
func TestEnhanceAppendsUsageNode(t *testing.T) {
	store := newFakeStore()
	usage := &model.Usage{UsedBytes: uint64(1.5 * giB), TotalBytes: 10 * giB, ResetDay: 20}
	snapNodes := sampleNodes()
	store.set("tag1", model.FormatV2Ray, &state.Snapshot{Nodes: snapNodes, Usage: usage})
	p := &fakePlugin{name: "p1", handle: appendSuffix("|p1")}
	h := newHandler(store, []plugin.Plugin{p}, fakeTable{tag: "tag1", hit: true}, fixedNow())

	rec := doNodes(h, "/nodes?protocol=v2ray&etag=e&enhance_extra=1")
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", rec.Code)
	}
	if p.calls != 1 {
		t.Fatalf("插件应被调用一次，实际 %d", p.calls)
	}
	want := "V2RAY:n1|p1,n2,当前已经使用：1.50GiB/10.00GiB，月结日20日。(还有5日)"
	if body := rec.Body.String(); body != want {
		t.Fatalf("用量节点输出不符:\n期望 %q\n实际 %q", want, body)
	}
	if snapNodes[0].Name != "n1" {
		t.Fatalf("原始快照节点不应被修改，实际 %q", snapNodes[0].Name)
	}
}

// TestEnhancePluginOrder 校验插件按配置顺序执行。
func TestEnhancePluginOrder(t *testing.T) {
	store := newFakeStore()
	store.set("tag1", model.FormatV2Ray, &state.Snapshot{Nodes: sampleNodes()})
	p1 := &fakePlugin{name: "a", handle: appendSuffix("|a")}
	p2 := &fakePlugin{name: "b", handle: appendSuffix("|b")}
	h := newHandler(store, []plugin.Plugin{p1, p2}, fakeTable{tag: "tag1", hit: true}, fixedNow())

	rec := doNodes(h, "/nodes?protocol=v2ray&etag=e&enhance_extra=1")
	if body := rec.Body.String(); body != "V2RAY:n1|a|b,n2" {
		t.Fatalf("插件顺序输出不符: %q", body)
	}
}

// TestEnhancePluginErrorDegrades 校验单个插件报错时降级跳过、响应继续。
func TestEnhancePluginErrorDegrades(t *testing.T) {
	store := newFakeStore()
	store.set("tag1", model.FormatV2Ray, &state.Snapshot{Nodes: sampleNodes()})
	bad := &fakePlugin{name: "bad", handle: func(plugin.Context, []*model.Node) ([]*model.Node, error) {
		return nil, errors.New("插件故障")
	}}
	good := &fakePlugin{name: "good", handle: appendSuffix("|ok")}
	h := newHandler(store, []plugin.Plugin{bad, good}, fakeTable{tag: "tag1", hit: true}, fixedNow())

	rec := doNodes(h, "/nodes?protocol=v2ray&etag=e&enhance_extra=1")
	if rec.Code != http.StatusOK {
		t.Fatalf("插件报错不应返回错误码，实际 %d", rec.Code)
	}
	if body := rec.Body.String(); body != "V2RAY:n1|ok,n2" {
		t.Fatalf("降级后输出不符: %q", body)
	}
	if bad.calls != 1 || good.calls != 1 {
		t.Fatalf("插件调用次数异常 bad=%d good=%d", bad.calls, good.calls)
	}
}

// TestPing 校验 /ping 仅接受 POST。
func TestPing(t *testing.T) {
	h := newHandler(newFakeStore(), nil, fakeTable{}, fixedNow())

	post := httptest.NewRecorder()
	h.handlePing(post, httptest.NewRequest(http.MethodPost, "/ping", nil))
	if post.Code != http.StatusOK {
		t.Fatalf("POST 期望 200，实际 %d", post.Code)
	}
	if ct := post.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("期望 application/json，实际 %q", ct)
	}
	if body := post.Body.String(); body != `{"data":"pong"}` {
		t.Fatalf("响应体不符: %q", body)
	}

	get := httptest.NewRecorder()
	h.handlePing(get, httptest.NewRequest(http.MethodGet, "/ping", nil))
	if get.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET 期望 405，实际 %d", get.Code)
	}
}
