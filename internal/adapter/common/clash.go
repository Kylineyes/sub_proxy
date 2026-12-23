package common

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"jmsproxy/internal/model"
	"jmsproxy/internal/protocol"
)

// clashDocument 抽取 proxies、proxy-groups 与 rules。
type clashDocument struct {
	Proxies     []map[string]any `yaml:"proxies"`
	ProxyGroups []map[string]any `yaml:"proxy-groups"`
	Rules       []string         `yaml:"rules"`
}

// ParseClash 解析 clash YAML 文档，仅取顶层 proxies 列表。
func ParseClash(body string) (*model.Subscription, error) {
	return ParseClashWithOptions(body, ParseOptions{})
}

// ParseClashWithOptions 按解析选项解析 clash YAML 文档。
func ParseClashWithOptions(body string, options ParseOptions) (*model.Subscription, error) {
	var doc clashDocument
	if err := yaml.Unmarshal([]byte(body), &doc); err != nil {
		return nil, fmt.Errorf("解析 clash YAML 失败: %w", err)
	}
	nodes := make([]*model.Node, 0, len(doc.Proxies))
	for _, proxy := range doc.Proxies {
		rawType, _ := stringValue(proxy["type"])
		name := strings.ToLower(strings.TrimSpace(rawType))
		if !options.allow(name) {
			continue
		}
		if _, supported := protocol.Normalize(name); !supported && options.DropUnsupported {
			options.unsupported(name)
			continue
		}
		node, ok := clashProxyToNode(proxy)
		if !ok {
			continue
		}
		nodes = append(nodes, node)
	}
	policy := &model.ClashPolicy{Groups: make([]model.ProxyGroup, 0, len(doc.ProxyGroups)),
		Rules: append([]string(nil), doc.Rules...)}
	for _, raw := range doc.ProxyGroups {
		if group, ok := clashGroupFromMap(raw); ok {
			policy.Groups = append(policy.Groups, group)
		}
	}
	return &model.Subscription{
		Format:    model.FormatClash,
		FetchedAt: time.Now(),
		Nodes:     nodes,
		Clash:     policy,
	}, nil
}

// clashGroupFromMap 将上游代理组转为结构化模型，未识别字段进入 Extra。
func clashGroupFromMap(raw map[string]any) (model.ProxyGroup, bool) {
	name, _ := stringValue(raw["name"])
	groupType, _ := stringValue(raw["type"])
	if name == "" || groupType == "" {
		return model.ProxyGroup{}, false
	}
	group := model.ProxyGroup{
		Name:    name,
		Type:    groupType,
		Proxies: stringSlice(raw["proxies"]),
		Extra:   map[string]any{},
	}
	if url, ok := stringValue(raw["url"]); ok {
		group.URL = url
	}
	if interval, ok := intValue(raw["interval"]); ok {
		group.Interval = &interval
	}
	if tolerance, ok := intValue(raw["tolerance"]); ok {
		group.Tolerance = &tolerance
	}
	if lazy, ok := boolValue(raw["lazy"]); ok {
		group.Lazy = &lazy
	}
	known := map[string]struct{}{
		"name": {}, "type": {}, "proxies": {}, "url": {},
		"interval": {}, "tolerance": {}, "lazy": {},
	}
	for key, value := range raw {
		if _, ok := known[key]; ok {
			continue
		}
		group.Extra[key] = value
	}
	if len(group.Extra) == 0 {
		group.Extra = nil
	}
	return group, true
}

// stringSlice 将 YAML 列表转为字符串列表，非列表或空值返回 nil。
func stringSlice(value any) []string {
	list, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if text, ok := stringValue(item); ok {
			out = append(out, text)
		}
	}
	return out
}

// clashProxyToNode 将单个 clash 代理映射转换为统一节点，并保留完整原始映射。
func clashProxyToNode(proxy map[string]any) (*model.Node, bool) {
	name, _ := stringValue(proxy["name"])
	rawProtocol, _ := stringValue(proxy["type"])
	server, _ := stringValue(proxy["server"])
	portVal, ok := intValue(proxy["port"])
	if !ok || server == "" || rawProtocol == "" {
		return nil, false
	}
	nodeProtocol := model.Protocol(strings.ToLower(rawProtocol))
	if normalized, ok := protocol.Normalize(rawProtocol); ok {
		nodeProtocol = normalized
	}
	node := &model.Node{
		Name:     name,
		Protocol: nodeProtocol,
		Server:   server,
		Port:     uint16(portVal),
		Raw:      deepCopyMap(proxy),
	}
	if v, ok := stringValue(proxy["cipher"]); ok {
		node.Credentials.Cipher = model.StringPtr(v)
	}
	if v, ok := stringValue(proxy["password"]); ok {
		node.Credentials.Password = model.StringPtr(v)
	}
	if v, ok := stringValue(proxy["uuid"]); ok {
		node.Credentials.UUID = model.StringPtr(v)
	}
	if v, ok := stringValue(proxy["network"]); ok {
		node.Transport = &model.Transport{Type: model.StringPtr(v)}
	}
	if v, ok := stringValue(proxy["flow"]); ok {
		node.Flow = model.StringPtr(v)
	}
	if v, ok := boolValue(proxy["udp"]); ok {
		node.UDP = model.BoolPtr(v)
	}
	applyClashTLS(node, proxy)
	return node, true
}

// applyClashTLS 从 clash 代理映射中读取 TLS、SNI、指纹与 REALITY 配置。
func applyClashTLS(node *model.Node, proxy map[string]any) {
	tlsVal, hasTLS := boolValue(proxy["tls"])
	sni, hasSNI := stringValue(proxy["servername"])
	fp, hasFP := stringValue(proxy["client-fingerprint"])
	realityMap, hasReality := proxy["reality-opts"].(map[string]any)
	if !hasTLS && !hasSNI && !hasFP && !hasReality {
		return
	}
	tls := ensureTLS(node)
	if hasTLS {
		tls.Enabled = model.BoolPtr(tlsVal)
	}
	if hasSNI {
		tls.SNI = model.StringPtr(sni)
	}
	if hasFP {
		tls.Fingerprint = model.StringPtr(fp)
	}
	if hasReality {
		reality := &model.Reality{}
		if v, ok := stringValue(realityMap["public-key"]); ok {
			reality.PublicKey = model.StringPtr(v)
		}
		if v, ok := stringValue(realityMap["short-id"]); ok {
			reality.ShortID = model.StringPtr(v)
		}
		tls.Reality = reality
	}
}

// stringValue 将 YAML 标量转为字符串，nil 视为缺失。
func stringValue(v any) (string, bool) {
	switch t := v.(type) {
	case nil:
		return "", false
	case string:
		return t, true
	default:
		return fmt.Sprintf("%v", t), true
	}
}

// intValue 将 YAML 数值或数字字符串转为 int。
func intValue(v any) (int, bool) {
	switch t := v.(type) {
	case int:
		return t, true
	case int64:
		return int(t), true
	case float64:
		return int(t), true
	case string:
		if n, err := strconv.Atoi(t); err == nil {
			return n, true
		}
	}
	return 0, false
}

// ensureTLS 按需创建并返回节点的 TLS 配置。
func ensureTLS(node *model.Node) *model.TLSConfig {
	if node.TLS == nil {
		node.TLS = &model.TLSConfig{}
	}
	return node.TLS
}

// boolValue 将 YAML 布尔或布尔字符串转为 bool。
func boolValue(v any) (bool, bool) {
	switch t := v.(type) {
	case bool:
		return t, true
	case string:
		if b, err := strconv.ParseBool(t); err == nil {
			return b, true
		}
	}
	return false, false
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
