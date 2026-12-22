// Package adapter 定义网点 adapter 契约与注册表。
package adapter

import (
	"context"
	"fmt"
	"sort"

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

// Registry 保存类型到实现的映射。
type Registry struct {
	items map[string]Adapter
}

// NewRegistry 创建空注册表。
func NewRegistry() *Registry {
	return &Registry{items: map[string]Adapter{}}
}

// Register 注册一个 adapter 实现。
// 类型为空、实现为空或类型重复时返回错误，避免后注册者静默覆盖先注册者。
func (r *Registry) Register(a Adapter) error {
	if a == nil {
		return fmt.Errorf("adapter 实现不能为空")
	}
	name := a.Type()
	if name == "" {
		return fmt.Errorf("adapter 类型不能为空")
	}
	if _, ok := r.items[name]; ok {
		return fmt.Errorf("adapter 类型重复注册: %s", name)
	}
	r.items[name] = a
	return nil
}

// Get 按类型取回实现。
func (r *Registry) Get(name string) (Adapter, bool) {
	a, ok := r.items[name]
	return a, ok
}

// Types 返回已注册的类型列表。
func (r *Registry) Types() []string {
	out := make([]string, 0, len(r.items))
	for name := range r.items {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
