package adapter

import (
	"context"
	"strings"
	"testing"

	"jmsproxy/internal/model"
)

type stubAdapter struct{ name string }

func (s stubAdapter) Type() string { return s.name }

func (s stubAdapter) Fetch(context.Context, string) (string, error) { return "", nil }

func (s stubAdapter) Parse(string) (*model.Subscription, error) { return &model.Subscription{}, nil }

func TestRegisterDuplicate(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register(stubAdapter{name: "foo"}); err != nil {
		t.Fatalf("首次注册应成功: %v", err)
	}
	err := registry.Register(stubAdapter{name: "foo"})
	if err == nil || !strings.Contains(err.Error(), "重复注册") {
		t.Fatalf("重复注册应返回错误，实际: %v", err)
	}
}

func TestRegisterInvalid(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register(nil); err == nil {
		t.Fatal("空实现应返回错误")
	}
	if err := registry.Register(stubAdapter{}); err == nil {
		t.Fatal("空类型应返回错误")
	}
}

func TestTypesSorted(t *testing.T) {
	registry := NewRegistry()
	_ = registry.Register(stubAdapter{name: "zeta"})
	_ = registry.Register(stubAdapter{name: "alpha"})
	got := registry.Types()
	if len(got) != 2 || got[0] != "alpha" || got[1] != "zeta" {
		t.Fatalf("类型列表应排序: %v", got)
	}
}
