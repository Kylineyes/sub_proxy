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
	if got := registry.Types(); len(got) != 2 || got[0] != "justmysocks" || got[1] != "oneclash" {
		t.Fatalf("内置类型列表异常: %v", got)
	}
	if err := RegisterAll(registry); err == nil {
		t.Fatal("重复注册应返回错误")
	}
}
