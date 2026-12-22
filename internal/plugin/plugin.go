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
	Session      *Session
}

// Key 是插件间交换数据的类型化键。
type Key string

// Session 保存一次请求内的插件共享数据，不写入状态，不参与编码。
// Geo 按服务器地址索引；Values 供插件之间传递自定义结果。
type Session struct {
	geo     model.GeoTable
	values  map[Key]any
	renames map[string]string
}

// NewSession 创建请求级会话，并复制传入的地理信息表。
func NewSession(geo model.GeoTable) *Session {
	table := make(model.GeoTable, len(geo))
	for server, info := range geo {
		table[server] = info
	}
	return &Session{geo: table, values: map[Key]any{}, renames: map[string]string{}}
}

// Geo 按服务器地址读取地理信息。
func (s *Session) Geo(server string) (model.GeoInfo, bool) {
	if s == nil {
		return model.GeoInfo{}, false
	}
	info, ok := s.geo[server]
	return info, ok
}

// GeoFor 先按服务器地址精确查找，再按节点服务标识回退查找。
func (s *Session) GeoFor(node *model.Node) (model.GeoInfo, bool) {
	if node == nil {
		return model.GeoInfo{}, false
	}
	if identity := node.Identity(); identity != "" {
		if info, ok := s.Geo(identity); ok {
			return info, true
		}
	}
	return s.Geo(node.Server)
}

// SetGeo 写入或更新某服务器地址的地理信息。
func (s *Session) SetGeo(server string, info model.GeoInfo) {
	if s == nil {
		return
	}
	if s.geo == nil {
		s.geo = model.GeoTable{}
	}
	s.geo[server] = info
}

// SetGeoFor 按节点服务标识写入地理信息，避免同一服务器的多个节点重复存储。
func (s *Session) SetGeoFor(node *model.Node, info model.GeoInfo) {
	if node == nil {
		return
	}
	if identity := node.Identity(); identity != "" {
		s.SetGeo(identity, info)
	}
	s.SetGeo(node.Server, info)
}

// Set 保存插件自定义结果。
func (s *Session) Set(key Key, value any) {
	if s == nil {
		return
	}
	s.values[key] = value
}

// Get 读取插件自定义结果。
func (s *Session) Get(key Key) (any, bool) {
	if s == nil {
		return nil, false
	}
	value, ok := s.values[key]
	return value, ok
}

// AddRename 记录节点旧名到新名的映射。
func (s *Session) AddRename(oldName, newName string) {
	if s == nil || oldName == "" || oldName == newName {
		return
	}
	s.renames[oldName] = newName
}

// Renames 返回改名映射副本。
func (s *Session) Renames() map[string]string {
	if s == nil {
		return nil
	}
	out := make(map[string]string, len(s.renames))
	for oldName, newName := range s.renames {
		out[oldName] = newName
	}
	return out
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
