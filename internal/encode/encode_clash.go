package encode

import (
	"fmt"

	"gopkg.in/yaml.v3"

	"jmsproxy/internal/model"
)

// clashOutput 是 clash YAML 的顶层结构，字段声明顺序即输出顺序。
type clashOutput struct {
	Proxies     []map[string]any `yaml:"proxies"`
	ProxyGroups []map[string]any `yaml:"proxy-groups"`
	Rules       []string         `yaml:"rules"`
}

// Clash 输出 clash YAML。存在上游策略时保留其代理组与规则，并按改名映射修正组引用。
func Clash(nodes []*model.Node, policy *model.ClashPolicy, renames map[string]string) (string, error) {
	proxies := make([]map[string]any, 0, len(nodes))
	names := make([]string, 0, len(nodes)+1)
	for _, node := range nodes {
		if node == nil {
			continue
		}
		proxies = append(proxies, buildClashProxy(node))
		names = append(names, node.Name)
	}
	groups, rules := buildPolicy(policy, names, renames)
	doc := clashOutput{Proxies: proxies, ProxyGroups: groups, Rules: rules}
	data, err := yaml.Marshal(doc)
	if err != nil {
		return "", fmt.Errorf("生成 clash YAML 失败: %w", err)
	}
	return string(data), nil
}

// buildPolicy 优先输出上游策略；无上游代理组时生成默认 PROXY 组。
func buildPolicy(policy *model.ClashPolicy, names []string, renames map[string]string) (
	[]map[string]any, []string) {
	if policy == nil || len(policy.Groups) == 0 {
		group := map[string]any{
			"name": "PROXY", "type": "select", "proxies": append(names, "DIRECT"),
		}
		return []map[string]any{group}, []string{"MATCH,PROXY"}
	}
	groups := make([]map[string]any, 0, len(policy.Groups))
	for _, item := range policy.Groups {
		group := deepCopyMap(item.Extra)
		group["name"] = item.Name
		group["type"] = item.Type
		if len(item.Proxies) > 0 {
			group["proxies"] = mapNames(item.Proxies, renames)
		}
		if item.URL != "" {
			group["url"] = item.URL
		}
		if item.Interval != nil {
			group["interval"] = *item.Interval
		}
		if item.Tolerance != nil {
			group["tolerance"] = *item.Tolerance
		}
		if item.Lazy != nil {
			group["lazy"] = *item.Lazy
		}
		groups = append(groups, group)
	}
	rules := append([]string(nil), policy.Rules...)
	if len(rules) == 0 {
		rules = []string{"MATCH," + policy.Groups[0].Name}
	}
	return groups, rules
}

// mapNames 按改名映射替换组内引用的节点名，并去重。
func mapNames(names []string, renames map[string]string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(names))
	for _, name := range names {
		mapped := name
		if next, ok := renames[name]; ok {
			mapped = next
		}
		if _, ok := seen[mapped]; ok {
			continue
		}
		seen[mapped] = struct{}{}
		out = append(out, mapped)
	}
	return out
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
