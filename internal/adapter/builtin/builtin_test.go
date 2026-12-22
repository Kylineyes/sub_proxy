package builtin

import (
	"testing"

	"jmsproxy/internal/adapter"
)

func TestRegisterAll(t *testing.T) {
	registry := adapter.NewRegistry()
	if err := RegisterAll(registry); err != nil {
		t.Fatalf("注册内置 adapter 失败: %v", err)
	}
	if _, ok := registry.Get("justmysocks"); !ok {
		t.Fatal("justmysocks 未注册")
	}
	if got := registry.Types(); len(got) != 1 || got[0] != "justmysocks" {
		t.Fatalf("内置类型列表异常: %v", got)
	}
	if err := RegisterAll(registry); err == nil {
		t.Fatal("重复注册应返回错误")
	}
}
