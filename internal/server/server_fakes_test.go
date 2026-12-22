package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"jmsproxy/internal/config"
	"jmsproxy/internal/mapping"
	"jmsproxy/internal/model"
	"jmsproxy/internal/plugin"
	"jmsproxy/internal/state"
)

// fakeStore 是内存状态存储替身，仅实现测试所需行为。
type fakeStore struct {
	snapshots map[string]*state.Snapshot
}

// newFakeStore 创建空的假存储。
func newFakeStore() *fakeStore {
	return &fakeStore{snapshots: map[string]*state.Snapshot{}}
}

// snapKey 生成快照键。
func snapKey(accessTag string, format model.Format) string {
	return accessTag + "|" + string(format)
}

// set 预置某 access_tag 某格式的快照。
func (s *fakeStore) set(accessTag string, format model.Format, snap *state.Snapshot) {
	s.snapshots[snapKey(accessTag, format)] = snap
}

func (s *fakeStore) Update(string, model.Format, string, *model.Subscription) {}

func (s *fakeStore) MarkFailed(string, string, error) {}

func (s *fakeStore) SetUsage(string, *model.Usage) {}

func (s *fakeStore) SetGeo(string, model.GeoTable) {}

// Snapshot 返回预置快照。
func (s *fakeStore) Snapshot(accessTag string, format model.Format) (*state.Snapshot, bool) {
	snap, ok := s.snapshots[snapKey(accessTag, format)]
	return snap, ok
}

// fakeTable 固定返回同一 subscription 命中结果。
type fakeTable struct {
	tag string
	hit bool
}

func (t fakeTable) CheckTag(string, time.Time) (string, bool) { return t.tag, t.hit }

// fakePlugin 记录调用次数并可注入加工逻辑。
type fakePlugin struct {
	name   string
	calls  int
	handle func(pc plugin.Context, in []*model.Node) ([]*model.Node, error)
}

func (p *fakePlugin) Name() string { return p.name }

func (p *fakePlugin) Apply(_ context.Context, pc plugin.Context, in []*model.Node) ([]*model.Node, error) {
	p.calls++
	if p.handle != nil {
		return p.handle(pc, in)
	}
	return in, nil
}

// newHandler 构造注入替身的 handler。
func newHandler(store state.Store, plugins []plugin.Plugin, table mapping.Table, now time.Time) *handler {
	sub := config.Subscription{Name: "tag1", AccessTag: "tag1"}
	return &handler{
		cfg:        &config.Config{Mapping: []config.Mapping{}, Subscriptions: []config.Subscription{sub}},
		store:      store,
		subs:       map[string]config.Subscription{"tag1": sub},
		subPlugins: map[string][]plugin.Plugin{"tag1": plugins},
		log:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		newTable: func([]config.Mapping, time.Time) mapping.Table {
			return table
		},
		now:         func() time.Time { return now },
		encodeV2Ray: func(nodes []*model.Node) (string, error) { return "V2RAY:" + joinNames(nodes), nil },
		encodeClash: func(nodes []*model.Node, _ *model.ClashPolicy, _ map[string]string) (string, error) {
			return "CLASH:" + joinNames(nodes), nil
		},
	}
}

// joinNames 将节点名称拼接为稳定字符串，便于断言。
func joinNames(nodes []*model.Node) string {
	names := make([]string, 0, len(nodes))
	for _, n := range nodes {
		names = append(names, n.Name)
	}
	return strings.Join(names, ",")
}

// doNodes 以 GET 访问 /nodes 并返回响应记录器。
func doNodes(h *handler, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	h.handleNodes(rec, req)
	return rec
}

// sampleNodes 返回两个示例节点。
func sampleNodes() []*model.Node {
	return []*model.Node{{Name: "n1"}, {Name: "n2"}}
}
