package poller

import (
	"context"
	"sync"
	"sync/atomic"

	"jmsproxy/internal/model"
	"jmsproxy/internal/state"
)

// fakeAdapter 是 adapter.Adapter 的测试替身。
type fakeAdapter struct {
	typeName   string
	fetch      func(ctx context.Context, url string) (string, error)
	parse      func(body string) (*model.Subscription, error)
	fetchCount int64
}

func (a *fakeAdapter) Type() string { return a.typeName }

// Fetch 记录调用次数并转发到注入实现。
func (a *fakeAdapter) Fetch(ctx context.Context, url string) (string, error) {
	atomic.AddInt64(&a.fetchCount, 1)
	if a.fetch != nil {
		return a.fetch(ctx, url)
	}
	return "", nil
}

// Parse 转发到注入实现。
func (a *fakeAdapter) Parse(body string) (*model.Subscription, error) {
	if a.parse != nil {
		return a.parse(body)
	}
	return &model.Subscription{}, nil
}

// count 返回累计 Fetch 次数。
func (a *fakeAdapter) count() int { return int(atomic.LoadInt64(&a.fetchCount)) }

// updateRecord 记录一次 Update 调用。
type updateRecord struct {
	tag    string
	format model.Format
	source string
	sub    *model.Subscription
}

// failureRecord 记录一次 MarkFailed 调用。
type failureRecord struct {
	tag    string
	source string
	err    error
}

// recordStore 是 state.Store 的测试替身。
type recordStore struct {
	mu       sync.Mutex
	updates  []updateRecord
	failures []failureRecord
	usages   map[string]*model.Usage
	geos     map[string]model.GeoTable
	updateCh chan struct{}
}

// newRecordStore 创建记录型假存储。
func newRecordStore() *recordStore {
	return &recordStore{
		usages:   map[string]*model.Usage{},
		geos:     map[string]model.GeoTable{},
		updateCh: make(chan struct{}, 16),
	}
}

func (s *recordStore) Update(tag string, format model.Format, source string, sub *model.Subscription) {
	s.mu.Lock()
	s.updates = append(s.updates, updateRecord{tag, format, source, sub})
	s.mu.Unlock()
	select {
	case s.updateCh <- struct{}{}:
	default:
	}
}

func (s *recordStore) MarkFailed(tag, source string, err error) {
	s.mu.Lock()
	s.failures = append(s.failures, failureRecord{tag, source, err})
	s.mu.Unlock()
}

func (s *recordStore) SetUsage(tag string, usage *model.Usage) {
	s.mu.Lock()
	s.usages[tag] = usage
	s.mu.Unlock()
}

func (s *recordStore) SetGeo(tag string, geo model.GeoTable) {
	s.mu.Lock()
	s.geos[tag] = geo
	s.mu.Unlock()
}

// geoOf 返回某 access_tag 的地理信息表。
func (s *recordStore) geoOf(tag string) model.GeoTable {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.geos[tag]
}

func (s *recordStore) Snapshot(string, model.Format) (*state.Snapshot, bool) { return nil, false }

// snapshot 返回当前累计的更新与失败副本。
func (s *recordStore) snapshot() ([]updateRecord, []failureRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	updates := append([]updateRecord(nil), s.updates...)
	failures := append([]failureRecord(nil), s.failures...)
	return updates, failures
}

// usageOf 返回某 access_tag 的用量记录。
func (s *recordStore) usageOf(tag string) *model.Usage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.usages[tag]
}

// fakeAnnotator 记录调用并返回固定地名表。
type fakeAnnotator struct {
	calls   int
	country string
}

func (a *fakeAnnotator) Annotate(_ context.Context, nodes []*model.Node) model.GeoTable {
	a.calls++
	table := model.GeoTable{}
	for _, n := range nodes {
		if n != nil && n.Server != "" {
			table[n.Server] = model.GeoInfo{Country: a.country, City: "City"}
		}
	}
	return table
}
