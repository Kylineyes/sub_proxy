package server

import (
	"fmt"
	"time"

	"jmsproxy/internal/model"
)

// bytesPerGiB 为 1GiB 对应的字节数。
const bytesPerGiB = 1024 * 1024 * 1024

// usageText 生成流量提示节点的名称。
// 格式：当前已经使用：{used}GiB/{total}GiB，月结日{reset}日。(还有{days}日)
func usageText(usage *model.Usage, now time.Time) string {
	used := float64(usage.UsedBytes) / bytesPerGiB
	total := float64(usage.TotalBytes) / bytesPerGiB
	days := daysUntilReset(now, int(usage.ResetDay))
	return fmt.Sprintf("当前已经使用：%.2fGiB/%.2fGiB，月结日%d日。(还有%d日)",
		used, total, usage.ResetDay, days)
}

// daysUntilReset 计算从 now 到下一次月结日的天数。
func daysUntilReset(now time.Time, resetDay int) int {
	if resetDay <= 0 {
		return 0
	}
	loc := now.Location()
	year, month, day := now.Date()
	today := time.Date(year, month, day, 0, 0, 0, 0, loc)
	var next time.Time
	if day < resetDay {
		next = time.Date(year, month, clampDay(year, month, resetDay), 0, 0, 0, 0, loc)
	} else {
		next = time.Date(year, month+1, clampDay(year, month+1, resetDay), 0, 0, 0, 0, loc)
	}
	return int(next.Sub(today).Hours() / 24)
}

// clampDay 将月结日限制在指定月份的天数范围内。
func clampDay(year int, month time.Month, day int) int {
	last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if day > last {
		return last
	}
	return day
}
