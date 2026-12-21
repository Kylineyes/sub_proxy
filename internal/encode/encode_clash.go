package encode

import (
	"fmt"

	"gopkg.in/yaml.v3"

	"jmsproxy/internal/model"
)

// clashProxyGroup 表示一个选择组。
type clashProxyGroup struct {
	Name    string   `yaml:"name"`
	Type    string   `yaml:"type"`
	Proxies []string `yaml:"proxies"`
}

// clashOutput 是 clash YAML 的顶层结构，字段声明顺序即输出顺序。
type clashOutput struct {
	Proxies     []map[string]any  `yaml:"proxies"`
	ProxyGroups []clashProxyGroup `yaml:"proxy-groups"`
	Rules       []string          `yaml:"rules"`
}

// Clash 输出 clash YAML 文档：proxies、单一 PROXY 选择组与 MATCH 规则。
func Clash(nodes []*model.Node) (string, error) {
	proxies := make([]map[string]any, 0, len(nodes))
	names := make([]string, 0, len(nodes)+1)
	for _, node := range nodes {
		if node == nil {
			continue
		}
		proxies = append(proxies, buildClashProxy(node))
		names = append(names, node.Name)
	}
	names = append(names, "DIRECT")
	doc := clashOutput{
		Proxies: proxies,
		ProxyGroups: []clashProxyGroup{
			{Name: "PROXY", Type: "select", Proxies: names},
		},
		Rules: []string{"MATCH,PROXY"},
	}
	data, err := yaml.Marshal(doc)
	if err != nil {
		return "", fmt.Errorf("生成 clash YAML 失败: %w", err)
	}
	return string(data), nil
}

// buildClashProxy 以 Raw 为底深拷贝，再用规范字段覆盖 name/server/port/type 等。
func buildClashProxy(node *model.Node) map[string]any {
	proxy := make(map[string]any)
	if raw := node.WireRaw(); raw != nil {
		proxy = deepCopyMap(raw)
	}
	proxy["name"] = node.Name
	proxy["type"] = node.Protocol
	proxy["server"] = node.Server
	proxy["port"] = int(node.Port)
	if node.Credentials.Cipher != nil {
		proxy["cipher"] = *node.Credentials.Cipher
	}
	if node.Credentials.Password != nil {
		proxy["password"] = *node.Credentials.Password
	}
	if node.Credentials.UUID != nil {
		proxy["uuid"] = *node.Credentials.UUID
	}
	if node.Transport != nil && node.Transport.Type != nil {
		proxy["network"] = *node.Transport.Type
	}
	if node.Flow != nil {
		proxy["flow"] = *node.Flow
	}
	if node.UDP != nil {
		proxy["udp"] = *node.UDP
	}
	if node.TLS != nil {
		if node.TLS.Enabled != nil {
			proxy["tls"] = *node.TLS.Enabled
		}
		if node.TLS.SNI != nil {
			proxy["servername"] = *node.TLS.SNI
		}
		if node.TLS.Fingerprint != nil {
			proxy["client-fingerprint"] = *node.TLS.Fingerprint
		}
		if node.TLS.Reality != nil {
			reality := make(map[string]any)
			if node.TLS.Reality.PublicKey != nil {
				reality["public-key"] = *node.TLS.Reality.PublicKey
			}
			if node.TLS.Reality.ShortID != nil {
				reality["short-id"] = *node.TLS.Reality.ShortID
			}
			proxy["reality-opts"] = reality
		}
	}
	return proxy
}

// deepCopyMap 深拷贝字符串键映射。
func deepCopyMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for key, value := range in {
		out[key] = deepCopyValue(value)
	}
	return out
}

// deepCopyValue 深拷贝任意 YAML 值，保证 Raw 与来源互不影响。
func deepCopyValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		return deepCopyMap(t)
	case []any:
		cp := make([]any, len(t))
		for i, item := range t {
			cp[i] = deepCopyValue(item)
		}
		return cp
	default:
		return v
	}
}
