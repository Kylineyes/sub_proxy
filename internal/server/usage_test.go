package server

import (
	"testing"
	"time"

	"jmsproxy/internal/model"
)

// TestUsageText 校验用量文案的 GiB 与天数格式。
func TestUsageText(t *testing.T) {
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	usage := &model.Usage{UsedBytes: uint64(1.5 * giB), TotalBytes: 10 * giB, ResetDay: 20}
	want := "当前已经使用：1.50GiB/10.00GiB，月结日20日。(还有5日)"
	if got := usageText(usage, now); got != want {
		t.Fatalf("文案不符:\n期望 %q\n实际 %q", want, got)
	}
}

// TestDaysUntilReset 校验距下一个月结日的天数计算。
func TestDaysUntilReset(t *testing.T) {
	cases := []struct {
		name     string
		now      time.Time
		resetDay int
		want     int
	}{
		{"本月内", time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC), 20, 5},
		{"当天即结日", time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC), 15, 30},
		{"跨月", time.Date(2026, 6, 25, 0, 0, 0, 0, time.UTC), 5, 10},
		{"月末归零", time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC), 31, 28},
		{"零值", time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC), 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := daysUntilReset(c.now, c.resetDay); got != c.want {
				t.Fatalf("期望 %d，实际 %d", c.want, got)
			}
		})
	}
}
