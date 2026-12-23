// Package adapter 定义网点 adapter 契约与注册表。
package adapter

import (
	"context"
	"fmt"
	"sort"

	"jmsproxy/internal/config"
	"jmsproxy/internal/model"
)

// Adapter 表示一类网点订阅的抓取与解析规则。
type Adapter interface {
	// Type 返回 adapter 类型标识。
	Type() string
	// Fetch 按用户指定的 URL 取回订阅正文。
	Fetch(ctx context.Context, url string) (string, error)
	// Parse 探测格式并解析为统一订阅结构。
	Parse(body string) (*model.Subscription, error)
}

// Factory 按实例配置构造 adapter，实现可读取自己的 options。
type Factory func(cfg config.Adapter) (Adapter, error)

// Registry 保存类型到工厂的映射。
type Registry struct {
	factories map[string]Factory
}

// NewRegistry 创建空注册表。
func NewRegistry() *Registry {
	return &Registry{factories: map[string]Factory{}}
}

// Register 注册一个 adapter 工厂；类型为空、工厂为空或重复注册时返回错误。
func (r *Registry) Register(name string, factory Factory) error {
	if name == "" {
		return fmt.Errorf("adapter 类型不能为空")
	}
	if factory == nil {
		return fmt.Errorf("adapter 工厂不能为空")
	}
	if _, ok := r.factories[name]; ok {
		return fmt.Errorf("adapter 类型重复注册: %s", name)
	}
	r.factories[name] = factory
	return nil
}

// Build 按配置构造一个 adapter 实例。
func (r *Registry) Build(cfg config.Adapter) (Adapter, error) {
	factory, ok := r.factories[cfg.Type]
	if !ok {
		return nil, fmt.Errorf("adapter 类型未注册: %s", cfg.Type)
	}
	item, err := factory(cfg)
	if err != nil {
		return nil, fmt.Errorf("构造 adapter %s 失败: %w", cfg.Name, err)
	}
	if item == nil {
		return nil, fmt.Errorf("adapter %s 返回空实现", cfg.Name)
	}
	return item, nil
}

// Types 返回已注册的类型列表。
func (r *Registry) Types() []string {
	out := make([]string, 0, len(r.factories))
	for name := range r.factories {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
