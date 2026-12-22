// Package state 保存按 access_tag 聚合的订阅状态。
package state

import (
	"sort"
	"sync"
	"time"

	"jmsproxy/internal/config"
	"jmsproxy/internal/model"
)

// Snapshot 是某 access_tag 在指定格式下的只读快照。
type Snapshot struct {
	Nodes     []*model.Node
	Geo       model.GeoTable
	Clash     *model.ClashPolicy
	Usage     *model.Usage
	LastSync  time.Time
	LastError string
	PolicyErr string
}

// Store 定义状态存取契约。
type Store interface {
	Update(accessTag string, format model.Format, source string, sub *model.Subscription)
	MarkFailed(accessTag string, source string, err error)
	SetGeo(accessTag string, geo model.GeoTable)
	SetUsage(accessTag string, usage *model.Usage)
	Snapshot(accessTag string, format model.Format) (*Snapshot, bool)
}

// slotKey 标识同一 access_tag 下的一个来源槽位（来源 + 格式）。
type slotKey struct {
	source string
	format model.Format
}

// slot 保存某来源某格式最近一次成功解析的节点与用量。
type slot struct {
	nodes    []*model.Node
	usage    *model.Usage
	clash    *model.ClashPolicy
	lastSync time.Time
}

// tagState 保存单个 access_tag 的槽位、失败记录、最近同步时间与用量。
type tagState struct {
	mu       sync.RWMutex
	slots    map[slotKey]*slot
	failures map[string]string
	lastSync time.Time
	geo      model.GeoTable
	usage    *model.Usage
}

// newTagState 创建空的 access_tag 状态。
func newTagState() *tagState {
	return &tagState{
		slots:    map[slotKey]*slot{},
		failures: map[string]string{},
	}
}

// memStore 是 Store 的内存实现。
type memStore struct {
	mu    sync.RWMutex
	order map[string][]string
	tags  map[string]*tagState
}

// NewStore 按订阅配置中的 access_tag 与 adapter 顺序创建状态存储。
func NewStore(cfg *config.Config) Store {
	s := &memStore{
		order: map[string][]string{},
		tags:  map[string]*tagState{},
	}
	for tag, names := range cfg.AccessTagAdapters() {
		s.tags[tag] = newTagState()
		s.order[tag] = names
	}
	return s
}

// tag 取回或惰性创建指定 access_tag 的状态。
func (s *memStore) tag(accessTag string) *tagState {
	s.mu.RLock()
	st := s.tags[accessTag]
	s.mu.RUnlock()
	if st != nil {
		return st
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if st = s.tags[accessTag]; st == nil {
		st = newTagState()
		s.tags[accessTag] = st
	}
	return st
}

// sourcesOf 返回配置中该 access_tag 的实例顺序，构建后不再变化。
func (s *memStore) sourcesOf(accessTag string) []string {
	return s.order[accessTag]
}

// Update 覆盖对应 source/format 的槽位并刷新最近同步时间。
func (s *memStore) Update(accessTag string, format model.Format, source string, sub *model.Subscription) {
	st := s.tag(accessTag)
	st.mu.Lock()
	defer st.mu.Unlock()
	key := slotKey{source: source, format: format}
	sl := st.slots[key]
	if sl == nil {
		sl = &slot{}
		st.slots[key] = sl
	}
	if sub == nil {
		sl.nodes = nil
		sl.usage = nil
		sl.clash = nil
		sl.lastSync = time.Now()
	} else {
		sl.nodes = cloneNodes(sub.Nodes)
		sl.usage = cloneUsage(sub.Usage)
		sl.clash = clonePolicy(sub.Clash)
		if sub.FetchedAt.IsZero() {
			sl.lastSync = time.Now()
		} else {
			sl.lastSync = sub.FetchedAt
		}
	}
	if sl.lastSync.After(st.lastSync) {
		st.lastSync = sl.lastSync
	}
	// 该来源已成功刷新，清除历史错误。
	delete(st.failures, source)
}

// MarkFailed 记录来源错误但保留其旧数据。
func (s *memStore) MarkFailed(accessTag string, source string, err error) {
	st := s.tag(accessTag)
	st.mu.Lock()
	defer st.mu.Unlock()
	if err != nil {
		st.failures[source] = err.Error()
	} else {
		st.failures[source] = ""
	}
}

// SetUsage 按 access_tag 保存用量。
func (s *memStore) SetUsage(accessTag string, usage *model.Usage) {
	st := s.tag(accessTag)
	st.mu.Lock()
	defer st.mu.Unlock()
	st.usage = cloneUsage(usage)
}

// SetGeo 将地理信息合并到 access_tag 的结果表，允许不同来源先后补充。
func (s *memStore) SetGeo(accessTag string, geo model.GeoTable) {
	st := s.tag(accessTag)
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.geo == nil {
		st.geo = model.GeoTable{}
	}
	for server, info := range geo {
		st.geo[server] = info
	}
}

// Snapshot 按配置顺序合并各来源槽位，无任何数据时返回 false。
func (s *memStore) Snapshot(accessTag string, format model.Format) (*Snapshot, bool) {
	st := s.tag(accessTag)
	st.mu.RLock()
	defer st.mu.RUnlock()

	ordered := s.orderedSources(accessTag, st, format)
	merged := make([]*model.Node, 0)
	hasData := false
	for _, src := range ordered {
		sl := st.slots[slotKey{source: src, format: format}]
		if sl == nil || len(sl.nodes) == 0 {
			continue
		}
		hasData = true
		for _, n := range sl.nodes {
			if n != nil {
				merged = append(merged, n.Clone())
			}
		}
	}
	if !hasData {
		return nil, false
	}
	if format == model.FormatClash {
		merged = mergeClash(merged)
	}
	snap := &Snapshot{
		Nodes:     merged,
		Geo:       cloneGeo(st.geo),
		Usage:     cloneUsage(s.pickUsage(st, ordered, format)),
		LastSync:  st.lastSync,
		LastError: joinFailures(st.failures, ordered),
	}
	if format == model.FormatClash {
		policy, err := mergeClashPolicies(collectPolicies(st, ordered))
		if err != nil {
			snap.PolicyErr = err.Error()
		} else {
			snap.Clash = policy
		}
	}
	return snap, true
}

// collectPolicies 按来源顺序收集非空 clash 策略。
func collectPolicies(st *tagState, ordered []string) []*model.ClashPolicy {
	out := make([]*model.ClashPolicy, 0, len(ordered))
	for _, src := range ordered {
		sl := st.slots[slotKey{source: src, format: model.FormatClash}]
		if sl != nil && sl.clash != nil {
			out = append(out, sl.clash)
		}
	}
	return out
}

// orderedSources 返回配置顺序的来源，并追加未知来源（按字典序）以保持确定性。
func (s *memStore) orderedSources(accessTag string, st *tagState, format model.Format) []string {
	known := map[string]struct{}{}
	out := make([]string, 0, len(s.order))
	for _, src := range s.sourcesOf(accessTag) {
		if _, ok := known[src]; ok {
			continue
		}
		known[src] = struct{}{}
		out = append(out, src)
	}
	extra := make([]string, 0)
	for key := range st.slots {
		if key.format != format {
			continue
		}
		if _, ok := known[key.source]; !ok {
			extra = append(extra, key.source)
		}
	}
	sort.Strings(extra)
	return append(out, extra...)
}

// pickUsage 优先返回 access_tag 级用量，否则取首个非空槽位用量。
func (s *memStore) pickUsage(st *tagState, ordered []string, format model.Format) *model.Usage {
	if st.usage != nil {
		return st.usage
	}
	for _, src := range ordered {
		if sl := st.slots[slotKey{source: src, format: format}]; sl != nil && sl.usage != nil {
			return sl.usage
		}
	}
	return nil
}
