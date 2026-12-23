package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"jmsproxy/internal/model"
	"jmsproxy/internal/plugin"
	"jmsproxy/internal/state"
)

// TestEnhancePluginRewritesTrafficNode 校验插件可对用量提示节点二次改写。
func TestEnhancePluginRewritesTrafficNode(t *testing.T) {
	store := newFakeStore()
	usage := &model.Usage{UsedBytes: giB, TotalBytes: 10 * giB, ResetDay: 20}
	store.set("tag1", model.FormatV2Ray, &state.Snapshot{Nodes: sampleNodes(), Usage: usage})
	all := &fakePlugin{name: "all", handle: func(_ plugin.Context, in []*model.Node) ([]*model.Node, error) {
		for _, node := range in {
			node.Name += "|x"
		}
		return in, nil
	}}
	h := newHandler(store, []plugin.Plugin{all}, fakeTable{tag: "tag1", hit: true}, fixedNow())

	rec := doNodes(h, "/nodes?format=v2ray&etag=e&enhance_extra=1")
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	last := body[strings.LastIndex(body, ",")+1:]
	if !strings.Contains(last, "当前已经使用") || !strings.HasSuffix(last, "|x") {
		t.Fatalf("用量节点应被插件二次改写: %q", body)
	}
}

// TestLegacyProtocolParam 校验旧版 protocol 参数被当作 format 使用。
func TestLegacyProtocolParam(t *testing.T) {
	store := newFakeStore()
	store.set("tag1", model.FormatV2Ray, &state.Snapshot{Nodes: sampleNodes()})
	store.set("tag1", model.FormatClash, &state.Snapshot{Nodes: sampleNodes()})
	h := newHandler(store, nil, fakeTable{tag: "tag1", hit: true}, fixedNow())

	rec := doNodes(h, "/nodes?protocol=v2ray&etag=e")
	if rec.Code != http.StatusOK || rec.Body.String() != "V2RAY:n1,n2" {
		t.Fatalf("旧 protocol 参数应兼容: code=%d body=%q", rec.Code, rec.Body.String())
	}

	// format 优先于旧参数。
	rec = doNodes(h, "/nodes?format=clash&protocol=v2ray&etag=e")
	if rec.Code != http.StatusOK || rec.Body.String() != "CLASH:n1,n2" {
		t.Fatalf("format 应优先: code=%d body=%q", rec.Code, rec.Body.String())
	}
}

// TestNodesPolicyError 校验 clash 策略冲突时返回 500。
func TestNodesPolicyError(t *testing.T) {
	store := newFakeStore()
	store.set("tag1", model.FormatClash, &state.Snapshot{
		Nodes:     sampleNodes(),
		PolicyErr: "多来源 MATCH 规则冲突: A / B",
	})
	h := newHandler(store, nil, fakeTable{tag: "tag1", hit: true}, fixedNow())
	rec := doNodes(h, "/nodes?format=clash&etag=e")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("期望 500，实际 %d", rec.Code)
	}
}

// TestNodesRejectsNonGet 校验 /nodes 仅接受 GET。
func TestNodesRejectsNonGet(t *testing.T) {
	h := newHandler(newFakeStore(), nil, fakeTable{}, fixedNow())
	rec := httptest.NewRecorder()
	h.handleNodes(rec, httptest.NewRequest(http.MethodPost, "/nodes?format=v2ray&etag=e", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("期望 405，实际 %d", rec.Code)
	}
}
