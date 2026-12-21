// Package geo 提供入库前的 GeoIP 标注能力。
package geo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"jmsproxy/internal/config"
	"jmsproxy/internal/model"
)

const (
	// defaultBatchSize 是批量大小缺省时的兜底值。
	defaultBatchSize = 100
	// defaultTimeout 是单次 HTTP 请求的超时时间。
	defaultTimeout = 30 * time.Second
)

// Annotator 为节点补充国家与城市信息。
type Annotator interface {
	Annotate(ctx context.Context, nodes []*model.Node)
}

// geoEntry 是缓存中的一条成功结果。
type geoEntry struct {
	country string
	city    string
	expire  time.Time
}

// geoCache 是进程级成功结果缓存，仅保存成功查询。
type geoCache struct {
	mu    sync.Mutex
	items map[string]geoEntry
}

// cache 为全局缓存实例，跨标注器共享。
var cache = &geoCache{items: map[string]geoEntry{}}

// annotator 是基于 ip-api 批量接口的标注器。
type annotator struct {
	endpoint  string
	batchSize int
	interval  time.Duration
	ttl       time.Duration
	client    *http.Client
	log       *slog.Logger
}

// queryItem 是单条批量请求项。
type queryItem struct {
	Query string `json:"query"`
}

// queryResult 是批量响应中的单条结果。
type queryResult struct {
	Query   string `json:"query"`
	Status  string `json:"status"`
	Country string `json:"country"`
	City    string `json:"city"`
}

// New 按配置构造 GeoIP 标注器。
func New(cfg config.GeoIP, log *slog.Logger) Annotator {
	batchSize := cfg.BatchSize
	if batchSize <= 0 {
		batchSize = defaultBatchSize
	}
	interval := time.Duration(cfg.BatchIntervalSeconds) * time.Second
	if interval < 0 {
		interval = 0
	}
	return &annotator{
		endpoint:  cfg.Endpoint,
		batchSize: batchSize,
		interval:  interval,
		ttl:       time.Duration(cfg.CacheTTLHours) * time.Hour,
		client:    &http.Client{Timeout: defaultTimeout},
		log:       log,
	}
}

// Annotate 仅处理 IP 字面量，域名跳过；任一批失败则整轮不标注。
func (a *annotator) Annotate(ctx context.Context, nodes []*model.Node) {
	if len(nodes) == 0 {
		return
	}
	index := map[string][]*model.Node{}
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if net.ParseIP(n.Server) == nil {
			continue
		}
		index[n.Server] = append(index[n.Server], n)
	}
	if len(index) == 0 {
		return
	}
	now := time.Now()
	resolved := map[string]geoEntry{}
	pending := make([]string, 0, len(index))
	cache.mu.Lock()
	for ip := range index {
		if e, ok := cache.items[ip]; ok && now.Before(e.expire) {
			resolved[ip] = e
			continue
		}
		pending = append(pending, ip)
	}
	cache.mu.Unlock()
	if len(pending) > 0 {
		fetched, ok := a.query(ctx, pending)
		if !ok {
			return
		}
		cache.mu.Lock()
		for ip, e := range fetched {
			if a.ttl > 0 {
				e.expire = now.Add(a.ttl)
				cache.items[ip] = e
			}
			resolved[ip] = e
		}
		cache.mu.Unlock()
	}
	a.apply(index, resolved)
}

// query 按批查询，批间等待；任一批失败即返回 false。
func (a *annotator) query(ctx context.Context, ips []string) (map[string]geoEntry, bool) {
	result := map[string]geoEntry{}
	for start := 0; start < len(ips); start += a.batchSize {
		end := start + a.batchSize
		if end > len(ips) {
			end = len(ips)
		}
		entries, ok := a.post(ctx, ips[start:end])
		if !ok {
			return nil, false
		}
		for ip, e := range entries {
			result[ip] = e
		}
		if end < len(ips) && a.interval > 0 {
			select {
			case <-ctx.Done():
				return nil, false
			case <-time.After(a.interval):
			}
		}
	}
	return result, true
}

// post 发送一批查询并解析结果。
func (a *annotator) post(ctx context.Context, ips []string) (map[string]geoEntry, bool) {
	items := make([]queryItem, 0, len(ips))
	for _, ip := range ips {
		items = append(items, queryItem{Query: ip})
	}
	body, err := json.Marshal(items)
	if err != nil {
		a.warn("GeoIP 请求序列化失败", err)
		return nil, false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.endpoint, bytes.NewReader(body))
	if err != nil {
		a.warn("GeoIP 请求构造失败", err)
		return nil, false
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		a.warn("GeoIP 请求失败", err)
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		a.warn("GeoIP 响应状态异常", fmt.Errorf("status=%d", resp.StatusCode))
		return nil, false
	}
	var results []queryResult
	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		a.warn("GeoIP 响应解析失败", err)
		return nil, false
	}
	out := map[string]geoEntry{}
	for _, r := range results {
		if r.Status != "success" {
			continue
		}
		out[r.Query] = geoEntry{country: r.Country, city: r.City}
	}
	return out, true
}

// apply 将成功结果写入节点。
func (a *annotator) apply(index map[string][]*model.Node, resolved map[string]geoEntry) {
	for ip, nodes := range index {
		e, ok := resolved[ip]
		if !ok {
			continue
		}
		for _, n := range nodes {
			n.Geo = &model.GeoInfo{Country: e.country, City: e.city}
		}
	}
}

// warn 输出警告日志，允许日志器为空。
func (a *annotator) warn(msg string, err error) {
	if a.log == nil {
		return
	}
	a.log.Warn(msg, slog.String("error", err.Error()))
}
