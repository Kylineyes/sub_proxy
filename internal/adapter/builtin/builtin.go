// Package builtin 集中注册工程内置的 adapter 实现。
package builtin

import (
	"fmt"

	"jmsproxy/internal/adapter"
	"jmsproxy/internal/adapter/justmysocks"
)

// RegisterAll 将全部内置 adapter 注册到给定注册表。
// 新增网点时在此列表追加实现即可，未注册类型会在启动校验阶段被拒绝。
func RegisterAll(registry *adapter.Registry) error {
	for _, item := range all() {
		if err := registry.Register(item); err != nil {
			return fmt.Errorf("注册内置 adapter 失败: %w", err)
		}
	}
	return nil
}

// all 返回内置 adapter 实现列表，顺序即展示与注册顺序。
func all() []adapter.Adapter {
	return []adapter.Adapter{
		justmysocks.New(nil),
	}
}
