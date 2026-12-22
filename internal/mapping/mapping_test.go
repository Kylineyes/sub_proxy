package mapping

import (
	"testing"
	"time"

	"jmsproxy/internal/config"
)

// TestNewDropsExpired 验证构建时剔除过期项。
func TestNewDropsExpired(t *testing.T) {
	now := time.Date(2024, 3, 19, 12, 0, 0, 0, time.Local)
	tbl := New([]config.Mapping{
		{Etag: "old", Subscription: "a", ExpiredAt: "2024-03-18 23:59:59"},
		{Etag: "live", Subscription: "b", ExpiredAt: "2024-03-19 23:59:59"},
	}, now)
	if _, ok := tbl.CheckTag("old", now); ok {
		t.Fatal("过期项不应命中")
	}
	if tag, ok := tbl.CheckTag("live", now); !ok || tag != "b" {
		t.Fatalf("未过期项应命中: %q %v", tag, ok)
	}
}

// TestNewAllExpired 验证全部过期时无可用映射。
func TestNewAllExpired(t *testing.T) {
	now := time.Date(2024, 3, 19, 12, 0, 0, 0, time.Local)
	tbl := New([]config.Mapping{
		{Etag: "x", Subscription: "a", ExpiredAt: "2024-03-18"},
	}, now)
	if _, ok := tbl.CheckTag("x", now); ok {
		t.Fatal("全部过期时不应命中")
	}
}

// TestExactMatchOnly 验证仅精确匹配生效，结构相似或大小写不同均不命中。
func TestExactMatchOnly(t *testing.T) {
	now := time.Date(2024, 3, 19, 8, 0, 0, 0, time.Local)
	tbl := New([]config.Mapping{
		{Etag: "DEMO-ETAG", Subscription: "demo", ExpiredAt: "2099-12-31"},
	}, now)
	if tag, ok := tbl.CheckTag("DEMO-ETAG", now); !ok || tag != "demo" {
		t.Fatalf("精确匹配失败: %q %v", tag, ok)
	}
	for _, etag := range []string{"demo-etag", "DEMO-ETAG2", "JPabcdefghijkl", ""} {
		if _, ok := tbl.CheckTag(etag, now); ok {
			t.Fatalf("非精确值不应命中: %q", etag)
		}
	}
}
