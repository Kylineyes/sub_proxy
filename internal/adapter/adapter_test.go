package adapter

import (
	"context"
	"strings"
	"testing"

	"jmsproxy/internal/config"
	"jmsproxy/internal/model"
)

type stubAdapter struct{ name string }

func (s stubAdapter) Type() string { return s.name }

func (s stubAdapter) Fetch(context.Context, string) (string, error) { return "", nil }

func (s stubAdapter) Parse(string) (*model.Subscription, error) { return &model.Subscription{}, nil }

func stubFactory(cfg config.Adapter) (Adapter, error) {
	return stubAdapter{name: cfg.Type}, nil
}

func TestRegisterDuplicate(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register("foo", stubFactory); err != nil {
		t.Fatalf("首次注册应成功: %v", err)
	}
	err := registry.Register("foo", stubFactory)
	if err == nil || !strings.Contains(err.Error(), "重复注册") {
		t.Fatalf("重复注册应返回错误，实际: %v", err)
	}
}

func TestRegisterInvalid(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register("", stubFactory); err == nil {
		t.Fatal("空类型应返回错误")
	}
	if err := registry.Register("foo", nil); err == nil {
		t.Fatal("空工厂应返回错误")
	}
}

func TestTypesSorted(t *testing.T) {
	registry := NewRegistry()
	_ = registry.Register("zeta", stubFactory)
	_ = registry.Register("alpha", stubFactory)
	got := registry.Types()
	if len(got) != 2 || got[0] != "alpha" || got[1] != "zeta" {
		t.Fatalf("类型列表应排序: %v", got)
	}
}

func TestBuild(t *testing.T) {
	registry := NewRegistry()
	_ = registry.Register("foo", stubFactory)
	item, err := registry.Build(config.Adapter{Name: "n1", Type: "foo"})
	if err != nil || item == nil || item.Type() != "foo" {
		t.Fatalf("Build 失败: %v %+v", err, item)
	}
	if _, err := registry.Build(config.Adapter{Name: "n2", Type: "missing"}); err == nil {
		t.Fatal("未知类型应报错")
	}
}
