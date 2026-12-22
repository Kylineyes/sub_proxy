package state

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"jmsproxy/internal/config"
	"jmsproxy/internal/model"
)

// newNode 构造测试用节点。
func newNode(name, server string) *model.Node {
	return &model.Node{Name: name, Protocol: "ss", Server: server, Port: 443}
}

// newConfig 构造两个 access_tag 共三个来源的订阅配置。
func newConfig() *config.Config {
	return &config.Config{
		Adapters: []config.Adapter{{Name: "a1"}, {Name: "a2"}, {Name: "b1"}},
		Subscriptions: []config.Subscription{
			{Name: "s1", AccessTag: "t", Adapters: []string{"a1", "a2"}},
			{Name: "s2", AccessTag: "u", Adapters: []string{"b1"}},
		},
	}
}

// TestSnapshotEmpty 验证无数据时返回 false。
func TestSnapshotEmpty(t *testing.T) {
	store := NewStore(newConfig())
	if _, ok := store.Snapshot("t", model.FormatV2Ray); ok {
		t.Fatal("无数据时 Snapshot 应返回 false")
	}
	if _, ok := store.Snapshot("missing", model.FormatV2Ray); ok {
		t.Fatal("未知 access_tag 应返回 false")
	}
}

// TestUpdateMergeOrder 验证按配置顺序合并并刷新 LastSync。
func TestUpdateMergeOrder(t *testing.T) {
	store := NewStore(newConfig())
	early := time.Date(2024, 3, 19, 8, 0, 0, 0, time.UTC)
	late := early.Add(time.Minute)
	store.Update("t", model.FormatV2Ray, "a2", &model.Subscription{
		FetchedAt: late,
		Nodes:     []*model.Node{newNode("n2", "2.2.2.2")},
	})
	store.Update("t", model.FormatV2Ray, "a1", &model.Subscription{
		FetchedAt: early,
		Nodes:     []*model.Node{newNode("n1", "1.1.1.1")},
	})
	snap, ok := store.Snapshot("t", model.FormatV2Ray)
	if !ok {
		t.Fatal("应有快照")
	}
	if len(snap.Nodes) != 2 || snap.Nodes[0].Name != "n1" || snap.Nodes[1].Name != "n2" {
		t.Fatalf("合并顺序错误: %+v", namesOf(snap.Nodes))
	}
	if !snap.LastSync.Equal(late) {
		t.Fatalf("LastSync 应为最近一次: %v", snap.LastSync)
	}
	if snap.LastError != "" {
		t.Fatalf("不应有错误: %q", snap.LastError)
	}
}

// TestMarkFailedKeepsData 验证失败记录错误但保留旧数据，恢复后清除错误。
func TestMarkFailedKeepsData(t *testing.T) {
	store := NewStore(newConfig())
	store.Update("t", model.FormatV2Ray, "a1", &model.Subscription{
		FetchedAt: time.Now(),
		Nodes:     []*model.Node{newNode("n1", "1.1.1.1")},
	})
	store.MarkFailed("t", "a1", errors.New("boom"))
	snap, ok := store.Snapshot("t", model.FormatV2Ray)
	if !ok || len(snap.Nodes) != 1 {
		t.Fatalf("失败后应保留旧数据: %+v", snap)
	}
	if !strings.Contains(snap.LastError, "a1") || !strings.Contains(snap.LastError, "boom") {
		t.Fatalf("应记录来源错误: %q", snap.LastError)
	}
	store.Update("t", model.FormatV2Ray, "a1", &model.Subscription{
		FetchedAt: time.Now(),
		Nodes:     []*model.Node{newNode("n1", "1.1.1.1")},
	})
	snap, _ = store.Snapshot("t", model.FormatV2Ray)
	if snap.LastError != "" {
		t.Fatalf("成功刷新后应清除错误: %q", snap.LastError)
	}
}

// TestSetUsage 验证按 access_tag 保存用量。
func TestSetUsage(t *testing.T) {
	store := NewStore(newConfig())
	store.Update("t", model.FormatV2Ray, "a1", &model.Subscription{
		FetchedAt: time.Now(),
		Nodes:     []*model.Node{newNode("n1", "1.1.1.1")},
	})
	store.SetUsage("t", &model.Usage{UsedBytes: 10, TotalBytes: 100, ResetDay: 1})
	snap, ok := store.Snapshot("t", model.FormatV2Ray)
	if !ok || snap.Usage == nil {
		t.Fatal("应返回用量")
	}
	if snap.Usage.UsedBytes != 10 || snap.Usage.TotalBytes != 100 || snap.Usage.ResetDay != 1 {
		t.Fatalf("用量不匹配: %+v", snap.Usage)
	}
	if _, ok := store.Snapshot("u", model.FormatV2Ray); ok {
		t.Fatal("另一 access_tag 不应有数据")
	}
}

// TestClashMergeDedupe 验证 clash 合并去重与序号后缀。
func TestClashMergeDedupe(t *testing.T) {
	store := NewStore(newConfig())
	nodes := []*model.Node{
		newNode("A", "1.1.1.1"),
		newNode("A", "1.1.1.1"),
		newNode("A", "a.example.com"),
		newNode("B", "2.2.2.2"),
		newNode("B", "3.3.3.3"),
		newNode("C", "c1.example.com"),
		newNode("C", "c2.example.com"),
	}
	store.Update("t", model.FormatClash, "a1", &model.Subscription{Nodes: nodes})
	snap, ok := store.Snapshot("t", model.FormatClash)
	if !ok {
		t.Fatal("应有快照")
	}
	want := []string{"A", "B", "B#2", "C", "C#2"}
	if got := namesOf(snap.Nodes); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("clash 合并结果错误: got=%v want=%v", got, want)
	}
	if snap.Nodes[0].Server != "1.1.1.1" {
		t.Fatalf("同名同址应保留 IP: %s", snap.Nodes[0].Server)
	}
}

// TestConcurrentAccess 验证读写并发安全。
func TestConcurrentAccess(t *testing.T) {
	store := NewStore(newConfig())
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				store.Update("t", model.FormatV2Ray, "a1", &model.Subscription{
					FetchedAt: time.Now(),
					Nodes:     []*model.Node{newNode("n1", "1.1.1.1")},
				})
				_, _ = store.Snapshot("t", model.FormatV2Ray)
				store.MarkFailed("t", "a2", errors.New("x"))
			}
		}()
	}
	wg.Wait()
}

// namesOf 提取节点名称列表。
func namesOf(nodes []*model.Node) []string {
	out := make([]string, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, n.Name)
	}
	return out
}
