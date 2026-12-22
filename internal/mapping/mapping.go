// Package mapping 实现 etag 到 subscription 的精确映射。
package mapping

import (
	"time"

	"jmsproxy/internal/config"
)

// Table 表示某一时刻生效的映射表。
type Table interface {
	// CheckTag 返回 etag 对应的 subscription 名称。
	CheckTag(etag string, now time.Time) (string, bool)
}

// entry 是映射表中的一条有效记录。
type entry struct {
	etag         string
	subscription string
}

// table 是 Table 的默认实现。
type table struct {
	entries []entry
}

// New 按配置与当前时刻构建映射表，剔除已过期项并保留配置顺序。
func New(mappings []config.Mapping, now time.Time) Table {
	entries := make([]entry, 0, len(mappings))
	for _, m := range mappings {
		expiry, err := m.Expiry()
		if err != nil {
			continue
		}
		if expiry.Before(now) {
			continue
		}
		entries = append(entries, entry{etag: m.Etag, subscription: m.Subscription})
	}
	return &table{entries: entries}
}

// CheckTag 按 etag 精确匹配；未命中返回 false。
// now 保留在签名中，用于与请求时刻解耦的调用方与测试注入。
func (t *table) CheckTag(etag string, _ time.Time) (string, bool) {
	for _, e := range t.entries {
		if e.etag == etag {
			return e.subscription, true
		}
	}
	return "", false
}
