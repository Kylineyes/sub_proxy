// Package iptranslate 实现国家与城市名称的翻译插件。
//
// 翻译表来自 cfg.File 指向的 JSON 文件，结构为 {"country":{"英文":"中文"},"city":{...}}。
// 命中时把 Geo.Country、Geo.City 替换为中文；未命中时保留原值并写一条 warn 日志，
// 供后续补表排查。
package iptranslate

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"

	"jmsproxy/internal/config"
	"jmsproxy/internal/model"
	"jmsproxy/internal/plugin"
)

// logTarget 是未命中翻译时日志的 target 取值，便于按 target=translate 过滤。
const logTarget = "translate"

// translateFile 是翻译表文件的 JSON 结构：country 与 city 各为「英文→中文」映射。
type translateFile struct {
	Country map[string]string `json:"country"`
	City    map[string]string `json:"city"`
}

// impl 保存已加载的国家与城市翻译表。
type impl struct {
	country map[string]string
	city    map[string]string
}

// New 读取 cfg.File 指向的 JSON 翻译表并构造插件。
// 文件缺失或解析失败时返回错误，避免带病启动。
func New(cfg config.Plugin) (plugin.Plugin, error) {
	data, err := os.ReadFile(cfg.File)
	if err != nil {
		return nil, fmt.Errorf("读取翻译表失败: %w", err)
	}
	var file translateFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("解析翻译表失败: %w", err)
	}
	return &impl{country: file.Country, city: file.City}, nil
}

// Name 返回插件名，须与配置中的 ip_translate 保持一致。
func (p *impl) Name() string { return "ip_translate" }

// Apply 通过请求级 Session 逐节点翻译国家与城市；无地理信息的节点跳过。
func (p *impl) Apply(ctx context.Context, pc plugin.Context, in []*model.Node) ([]*model.Node, error) {
	seen := map[string]struct{}{}
	for _, node := range in {
		if node == nil || pc.Session == nil || node.IsTraffic() {
			continue
		}
		key := node.Identity()
		if key == "" {
			key = node.Server
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		info, ok := pc.Session.GeoFor(node)
		if !ok {
			continue
		}
		info.Country = p.lookup(p.country, "country", info.Country)
		info.City = p.lookup(p.city, "city", info.City)
		pc.Session.SetGeoFor(node, info)
	}
	return in, nil
}

// lookup 查表翻译单个字段：空值原样返回，命中返回中文，未命中记 warn 后返回英文原值。
func (p *impl) lookup(table map[string]string, kind, value string) string {
	if value == "" {
		return value
	}
	if zh, ok := table[value]; ok {
		return zh
	}
	slog.Default().Warn("未翻译", "target", logTarget, "kind", kind, "value", value)
	return value
}
