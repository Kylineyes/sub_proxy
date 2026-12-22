package justmysocks

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"jmsproxy/internal/model"
	"jmsproxy/internal/protocol"
)

// clashDocument 仅抽取解析所需的顶层 proxies 字段。
type clashDocument struct {
	Proxies []map[string]any `yaml:"proxies"`
}

// ParseClash 解析 clash YAML 文档，仅取顶层 proxies 列表。
func ParseClash(body string) (*model.Subscription, error) {
	var doc clashDocument
	if err := yaml.Unmarshal([]byte(body), &doc); err != nil {
		return nil, fmt.Errorf("解析 clash YAML 失败: %w", err)
	}
	nodes := make([]*model.Node, 0, len(doc.Proxies))
	for _, proxy := range doc.Proxies {
		node, ok := clashProxyToNode(proxy)
		if !ok {
			continue
		}
		nodes = append(nodes, node)
	}
	return &model.Subscription{
		Format:    model.FormatClash,
		FetchedAt: time.Now(),
		Nodes:     nodes,
	}, nil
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
