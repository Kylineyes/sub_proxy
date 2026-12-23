package poller

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"jmsproxy/internal/adapter"
	"jmsproxy/internal/config"
	"jmsproxy/internal/model"
)

// newDiscardLogger 返回丢弃输出的日志实例，避免测试噪音。
func newDiscardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// buildManager 组装测试管理器与注册表。
func buildManager(fa *fakeAdapter, store *recordStore, ann *fakeAnnotator, a config.Adapter) *Manager {
	cfg := &config.Config{
		Adapters: []config.Adapter{a},
		Subscriptions: []config.Subscription{
			{Name: "sub1", AccessTag: "tag1", Adapters: []string{a.Name}},
		},
	}
	adapters := map[string]adapter.Adapter{a.Name: fa}
	return New(cfg, adapters, store, ann, newDiscardLogger())
}

// waitUpdate 在超时前等待一次同步完成。
func waitUpdate(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(3 * time.Second):
		t.Fatal("等待同步超时")
	}
}

// successAdapter 返回解析成功的假 adapter。
func successAdapter() *fakeAdapter {
	return &fakeAdapter{
		typeName: "fake",
		fetch:    func(context.Context, string) (string, error) { return "body", nil },
		parse: func(string) (*model.Subscription, error) {
			return &model.Subscription{
				Format: model.FormatV2Ray,
				Nodes:  []*model.Node{{Name: "n1", Server: "1.1.1.1"}, {Name: "n2", Server: "2.2.2.2"}},
			}, nil
		},
	}
}

// TestSingleSyncThenStop 校验立即同步一次、填充字段、标注后入库且只执行一次。
func TestSingleSyncThenStop(t *testing.T) {
	fa := successAdapter()
	store := newRecordStore()
	ann := &fakeAnnotator{country: "中国"}
	a := config.Adapter{Name: "inst", Type: "fake", URL: "https://x/sub"}
	m := buildManager(fa, store, ann, a)

	m.Start(context.Background())
	waitUpdate(t, store.updateCh)
	m.Stop()

	updates, failures := store.snapshot()
	if len(updates) != 1 || len(failures) != 0 {
		t.Fatalf("期望 1 次更新 0 次失败，实际 %d/%d", len(updates), len(failures))
	}
	u := updates[0]
	if u.tag != "tag1" || u.format != model.FormatV2Ray || u.source != "inst" {
		t.Fatalf("更新元数据不符: %+v", u)
	}
	if u.sub.Adapter != "inst" || u.sub.AccessTag != "tag1" || u.sub.FetchedAt.IsZero() {
		t.Fatalf("订阅字段未正确填充: %+v", u.sub)
	}
	if len(u.sub.Nodes) != 2 {
		t.Fatalf("节点数量异常: %+v", u.sub.Nodes)
	}
	if geo := store.geoOf("tag1"); geo["1.1.1.1"].Country != "中国" {
		t.Fatalf("地理信息未写入状态: %+v", geo)
	}
	if ann.calls != 1 {
		t.Fatalf("标注应调用一次，实际 %d", ann.calls)
	}
	if fa.count() != 1 {
		t.Fatalf("单次同步应只抓取一次，实际 %d", fa.count())
	}
}

// TestFetchFailure 校验抓取失败时记录失败且不更新。
func TestFetchFailure(t *testing.T) {
	fa := &fakeAdapter{typeName: "fake", fetch: func(context.Context, string) (string, error) {
		return "", errors.New("上游失败 https://x/sub?service=ABCDEFGH&id=12345678")
	}}
	store := newRecordStore()
	a := config.Adapter{Name: "inst", Type: "fake", URL: "https://x/sub"}
	m := buildManager(fa, store, &fakeAnnotator{}, a)

	m.Start(context.Background())
	m.Stop()

	updates, failures := store.snapshot()
	if len(updates) != 0 || len(failures) != 1 {
		t.Fatalf("期望 0 次更新 1 次失败，实际 %d/%d", len(updates), len(failures))
	}
	if failures[0].tag != "tag1" || failures[0].source != "inst" {
		t.Fatalf("失败元数据不符: %+v", failures[0])
	}
}

// TestParseFailure 校验解析失败时记录失败且不更新。
func TestParseFailure(t *testing.T) {
	fa := &fakeAdapter{
		typeName: "fake",
		fetch:    func(context.Context, string) (string, error) { return "body", nil },
		parse:    func(string) (*model.Subscription, error) { return nil, errors.New("解析失败") },
	}
	store := newRecordStore()
	a := config.Adapter{Name: "inst", Type: "fake", URL: "https://x/sub"}
	m := buildManager(fa, store, &fakeAnnotator{}, a)

	m.Start(context.Background())
	m.Stop()

	updates, failures := store.snapshot()
	if len(updates) != 0 || len(failures) != 1 {
		t.Fatalf("期望 0 次更新 1 次失败，实际 %d/%d", len(updates), len(failures))
	}
}

// TestUsageParsed 校验用量 JSON 被正确解析并写入状态与订阅。
func TestUsageParsed(t *testing.T) {
	usageURL := "https://x/usage"
	fa := successAdapter()
	fa.fetch = func(_ context.Context, url string) (string, error) {
		if url == usageURL {
			return "{\"monthly_bw_limit_b\":10737418240,\"bw_counter_b\":1610612736,\"bw_reset_day_of_month\":20}", nil
		}
		return "body", nil
	}
	store := newRecordStore()
	a := config.Adapter{Name: "inst", Type: "fake", URL: "https://x/sub", Usage: usageURL}
	m := buildManager(fa, store, &fakeAnnotator{}, a)

	m.Start(context.Background())
	waitUpdate(t, store.updateCh)
	m.Stop()

	updates, failures := store.snapshot()
	if len(updates) != 1 || len(failures) != 0 {
		t.Fatalf("期望 1 次更新 0 次失败，实际 %d/%d", len(updates), len(failures))
	}
	usage := store.usageOf("tag1")
	if usage == nil {
		t.Fatal("用量未写入状态")
	}
	if usage.TotalBytes != 10737418240 || usage.UsedBytes != 1610612736 || usage.ResetDay != 20 {
		t.Fatalf("用量字段不符: %+v", usage)
	}
	if updates[0].sub.Usage == nil {
		t.Fatal("订阅未携带用量")
	}
}

// TestUsageFailureIndependent 校验用量失败不影响订阅状态。
func TestUsageFailureIndependent(t *testing.T) {
	usageURL := "https://x/usage"
	fa := successAdapter()
	fa.fetch = func(_ context.Context, url string) (string, error) {
		if url == usageURL {
			return "", errors.New("用量接口不可用")
		}
		return "body", nil
	}
	store := newRecordStore()
	a := config.Adapter{Name: "inst", Type: "fake", URL: "https://x/sub", Usage: usageURL}
	m := buildManager(fa, store, &fakeAnnotator{}, a)

	m.Start(context.Background())
	waitUpdate(t, store.updateCh)
	m.Stop()

	updates, failures := store.snapshot()
	if len(updates) != 1 || len(failures) != 0 {
		t.Fatalf("用量失败不应标记订阅失败，实际 %d/%d", len(updates), len(failures))
	}
	if store.usageOf("tag1") != nil {
		t.Fatal("用量失败时不应写入用量")
	}
	if updates[0].sub.Usage != nil {
		t.Fatal("用量失败时订阅不应携带用量")
	}
}

// TestPeriodicRepeat 校验 sync_frequency 大于 0 时按周期重复。
func TestPeriodicRepeat(t *testing.T) {
	fa := successAdapter()
	store := newRecordStore()
	a := config.Adapter{Name: "inst", Type: "fake", URL: "https://x/sub", SyncFrequency: 1}
	m := buildManager(fa, store, &fakeAnnotator{}, a)

	m.Start(context.Background())
	waitUpdate(t, store.updateCh)
	waitUpdate(t, store.updateCh)
	m.Stop()

	if fa.count() < 2 {
		t.Fatalf("周期同步应至少 2 次，实际 %d", fa.count())
	}
}

// TestStopCancelsBlockingFetch 校验 Stop 能取消进行中的抓取并等待退出。
func TestStopCancelsBlockingFetch(t *testing.T) {
	started := make(chan struct{})
	var once sync.Once
	fa := &fakeAdapter{typeName: "fake", fetch: func(ctx context.Context, _ string) (string, error) {
		once.Do(func() { close(started) })
		<-ctx.Done()
		return "", ctx.Err()
	}}
	store := newRecordStore()
	a := config.Adapter{Name: "inst", Type: "fake", URL: "https://x/sub"}
	m := buildManager(fa, store, &fakeAnnotator{}, a)

	m.Start(context.Background())
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("同步未启动")
	}
	done := make(chan struct{})
	go func() {
		m.Stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop 未能及时取消并退出")
	}
	_, failures := store.snapshot()
	if len(failures) != 1 {
		t.Fatalf("取消后应记录一次失败，实际 %d", len(failures))
	}
}
