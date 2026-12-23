// Package poller 负责按配置周期刷新各 adapter 实例的数据。
package poller

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"jmsproxy/internal/adapter"
	"jmsproxy/internal/config"
	"jmsproxy/internal/geo"
	"jmsproxy/internal/mask"
	"jmsproxy/internal/model"
	"jmsproxy/internal/state"
)

// usagePayload 对应用量接口返回的 JSON 字段。
// monthly_bw_limit_b 为月流量上限字节数，bw_counter_b 为已用字节数，
// bw_reset_day_of_month 为每月结算日。
type usagePayload struct {
	MonthlyBwLimitB   int64 `json:"monthly_bw_limit_b"`
	BwCounterB        int64 `json:"bw_counter_b"`
	BwResetDayOfMonth int   `json:"bw_reset_day_of_month"`
}

// Manager 管理全部轮询任务，每个 adapter 实例对应一个 goroutine。
type Manager struct {
	cfg      *config.Config
	adapters map[string]adapter.Adapter
	store    state.Store
	ann      geo.Annotator
	logger   *slog.Logger
	tags     map[string]string

	mu      sync.Mutex
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	started bool
}

// New 创建轮询管理器。
func New(cfg *config.Config, adapters map[string]adapter.Adapter, store state.Store, ann geo.Annotator,
	logger *slog.Logger) *Manager {
	if logger == nil {
		logger = slog.Default()
	}
	return &Manager{
		cfg:      cfg,
		adapters: adapters,
		store:    store,
		ann:      ann,
		logger:   logger,
		tags:     cfg.AdapterAccessTag(),
	}
}

// Start 为每个 adapter 实例启动一个轮询 goroutine，并立即同步一次。
// sync_frequency 为 0 时仅同步一次；大于 0 时按秒为周期重复。重复调用 Start 只生效一次。
func (m *Manager) Start(ctx context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.started {
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	m.cancel = cancel
	m.started = true
	for _, item := range m.cfg.Adapters {
		inst := item
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			m.loop(runCtx, inst)
		}()
	}
}

// Stop 取消全部轮询任务并等待 goroutine 退出，可重复调用。
func (m *Manager) Stop() {
	m.mu.Lock()
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	m.started = false
	m.mu.Unlock()
	m.wg.Wait()
}

// loop 先立即同步一次，再按配置周期重复同步。
func (m *Manager) loop(ctx context.Context, a config.Adapter) {
	m.syncOnce(ctx, a)
	if a.SyncFrequency == 0 {
		return
	}
	ticker := time.NewTicker(time.Duration(a.SyncFrequency) * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.syncOnce(ctx, a)
		}
	}
}

// syncOnce 完成单个 adapter 实例的一次同步。
func (m *Manager) syncOnce(ctx context.Context, a config.Adapter) {
	accessTag, ok := m.tags[a.Name]
	if !ok {
		err := fmt.Errorf("adapter 未被任何 subscription 引用: %s", a.Name)
		m.warn("adapter 未配置订阅", a, err)
		return
	}
	ad, ok := m.adapters[a.Name]
	if !ok {
		err := fmt.Errorf("adapter 实例未构建: %s", a.Name)
		m.store.MarkFailed(accessTag, a.Name, err)
		m.warn("adapter 实例未构建", a, err)
		return
	}
	body, err := ad.Fetch(ctx, a.URL)
	if err != nil {
		m.store.MarkFailed(accessTag, a.Name, err)
		m.warn("订阅抓取失败", a, err)
		return
	}
	sub, err := ad.Parse(body)
	if err != nil {
		m.store.MarkFailed(accessTag, a.Name, err)
		m.warn("订阅解析失败", a, err)
		return
	}
	sub.Adapter = a.Name
	sub.AccessTag = accessTag
	sub.FetchedAt = time.Now()
	if a.Usage != "" {
		usage, usageErr := m.fetchUsage(ctx, ad, a.Usage)
		if usageErr != nil {
			// 用量失败独立处理，不影响订阅状态与错误字段。
			m.warn("用量抓取失败", a, usageErr)
		} else {
			sub.Usage = usage
			m.store.SetUsage(accessTag, usage)
		}
	}
	if m.ann != nil {
		if geo := m.ann.Annotate(ctx, sub.Nodes); len(geo) > 0 {
			m.store.SetGeo(accessTag, geo)
		}
	}
	m.store.Update(accessTag, sub.Format, a.Name, sub)
}

// fetchUsage 抓取并解析用量接口返回的 JSON。
func (m *Manager) fetchUsage(ctx context.Context, ad adapter.Adapter, url string) (*model.Usage, error) {
	body, err := ad.Fetch(ctx, url)
	if err != nil {
		return nil, err
	}
	var payload usagePayload
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		return nil, fmt.Errorf("解析用量 JSON 失败: %w", err)
	}
	used := clampNonNegative(payload.BwCounterB)
	total := clampNonNegative(payload.MonthlyBwLimitB)
	reset := clampResetDay(payload.BwResetDayOfMonth)
	return &model.Usage{UsedBytes: uint64(used), TotalBytes: uint64(total), ResetDay: uint8(reset)}, nil
}

// clampNonNegative 将负值归零，避免无符号转换溢出。
func clampNonNegative(v int64) int64 {
	if v < 0 {
		return 0
	}
	return v
}

// clampResetDay 将结算日限制在 uint8 范围内。
func clampResetDay(v int) int {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

// warn 记录脱敏后的告警日志。
func (m *Manager) warn(msg string, a config.Adapter, err error) {
	m.logger.Warn(msg,
		slog.String("adapter", a.Name),
		slog.String("access_tag", m.tags[a.Name]),
		slog.String("error", mask.Credentials(err.Error())),
	)
}
