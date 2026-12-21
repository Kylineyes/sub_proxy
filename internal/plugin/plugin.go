// Package plugin 定义响应阶段插件契约与注册表。
package plugin

import (
	"context"
	"fmt"

	"jmsproxy/internal/config"
	"jmsproxy/internal/model"
)

// Context 携带本次请求的上下文。
type Context struct {
	EnhanceExtra bool
	AccessTag    string
}

// Plugin 表示一个响应阶段的加工插件。
type Plugin interface {
	Name() string
	Apply(ctx context.Context, pc Context, in []*model.Node) ([]*model.Node, error)
}

// Factory 根据配置构造插件实例。
type Factory func(cfg config.Plugin) (Plugin, error)

// Registry 保存插件工厂。
type Registry struct {
	factories map[string]Factory
}

// NewRegistry 创建空注册表。
func NewRegistry() *Registry {
	return &Registry{factories: map[string]Factory{}}
}

// Register 注册插件工厂。
func (r *Registry) Register(name string, f Factory) {
	r.factories[name] = f
}

// Build 按配置顺序构造插件链，名称必须全局唯一。
func (r *Registry) Build(cfgs []config.Plugin) ([]Plugin, error) {
	seen := map[string]struct{}{}
	out := make([]Plugin, 0, len(cfgs))
	for _, cfg := range cfgs {
		if _, ok := seen[cfg.Name]; ok {
			return nil, fmt.Errorf("插件重复: %s", cfg.Name)
		}
		seen[cfg.Name] = struct{}{}
		factory, ok := r.factories[cfg.Name]
		if !ok {
			return nil, fmt.Errorf("插件未注册: %s", cfg.Name)
		}
		p, err := factory(cfg)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}
