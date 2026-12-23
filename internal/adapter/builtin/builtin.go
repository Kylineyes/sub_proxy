// Package builtin 集中注册工程内置的 adapter 实现。
package builtin

import (
	"fmt"

	"jmsproxy/internal/adapter"
	"jmsproxy/internal/adapter/justmysocks"
	"jmsproxy/internal/adapter/oneclash"
)

// RegisterAll 将全部内置 adapter 工厂注册到给定注册表。
func RegisterAll(registry *adapter.Registry) error {
	for _, item := range all() {
		if err := registry.Register(item.name, item.factory); err != nil {
			return fmt.Errorf("注册内置 adapter 失败: %w", err)
		}
	}
	return nil
}

type entry struct {
	name    string
	factory adapter.Factory
}

// all 返回内置 adapter 工厂列表，顺序即展示与注册顺序。
func all() []entry {
	return []entry{
		{name: justmysocks.TypeName, factory: justmysocks.Factory},
		{name: oneclash.TypeName, factory: oneclash.Factory},
	}
}
