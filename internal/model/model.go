// Package model 定义工程的统一订阅结构与节点模型。
package model

import (
	"encoding/json"
	"strings"
	"time"
)

// Format 表示订阅来源的编码格式。
type Format string

// Protocol 表示节点协议类型。
type Protocol string

const (
	// ProtocolSS 表示 Shadowsocks 协议。
	ProtocolSS Protocol = "ss"
	// ProtocolVLESS 表示 VLESS 协议。
	ProtocolVLESS Protocol = "vless"
)

const (
	// FormatV2Ray 表示 v2ray 订阅（base64 包裹的链接列表）。
	FormatV2Ray Format = "v2ray"
	// FormatClash 表示 clash 订阅（YAML 文档）。
	FormatClash Format = "clash"
)

// Usage 表示一次用量统计结果。
type Usage struct {
	UsedBytes  uint64 `json:"used_bytes"`
	TotalBytes uint64 `json:"total_bytes"`
	ResetDay   uint8  `json:"reset_day"`
}

// Subscription 是 adapter 的唯一输出类型，也是 plugin 链的唯一输入输出类型。
type Subscription struct {
	Adapter   string    `json:"adapter"`
	AccessTag string    `json:"access_tag"`
	FetchedAt time.Time `json:"fetched_at"`
	Format    Format    `json:"format"`
	Nodes     []*Node   `json:"nodes"`
	Usage     *Usage    `json:"usage,omitempty"`
}

// Credentials 保存协议凭证，缺失字段保持 nil。
type Credentials struct {
	Cipher   *string `json:"cipher,omitempty"`
	Password *string `json:"password,omitempty"`
	UUID     *string `json:"uuid,omitempty"`
}

// Transport 保存传输层配置。
type Transport struct {
	Type   *string `json:"type,omitempty"`
	Header *string `json:"header,omitempty"`
}

// Reality 保存 REALITY 相关参数。
type Reality struct {
	PublicKey *string `json:"public_key,omitempty"`
	ShortID   *string `json:"short_id,omitempty"`
}

// TLSConfig 保存 TLS 配置。
type TLSConfig struct {
	Enabled     *bool    `json:"enabled,omitempty"`
	SNI         *string  `json:"sni,omitempty"`
	Fingerprint *string  `json:"fingerprint,omitempty"`
	Reality     *Reality `json:"reality,omitempty"`
}

// GeoInfo 保存入库前标注的国家与城市。
type GeoInfo struct {
	Country string `json:"country"`
	City    string `json:"city"`
}

// Node 是跨格式的统一节点表示；Raw 保存 clash 原始字段以便回写。
type Node struct {
	Name        string         `json:"name"`
	Protocol    Protocol       `json:"protocol"`
	Server      string         `json:"server"`
	Port        uint16         `json:"port"`
	Credentials Credentials    `json:"credentials"`
	Transport   *Transport     `json:"transport,omitempty"`
	TLS         *TLSConfig     `json:"tls,omitempty"`
	Flow        *string        `json:"flow,omitempty"`
	UDP         *bool          `json:"udp,omitempty"`
	Geo         *GeoInfo       `json:"geo,omitempty"`
	Raw         map[string]any `json:"raw,omitempty"`
	Source      string         `json:"source,omitempty"`
}

// Clone 返回节点的深拷贝，供响应阶段加工使用。
func (n *Node) Clone() *Node {
	if n == nil {
		return nil
	}
	data, err := json.Marshal(n)
	if err != nil {
		return nil
	}
	var out Node
	if err := json.Unmarshal(data, &out); err != nil {
		return nil
	}
	return &out
}

// CloneNodes 深拷贝节点列表。
func CloneNodes(in []*Node) []*Node {
	out := make([]*Node, 0, len(in))
	for _, node := range in {
		out = append(out, node.Clone())
	}
	return out
}

// StringPtr 返回字符串指针，便于构造可选字段。
func StringPtr(v string) *string { return &v }

// BoolPtr 返回布尔指针。
func BoolPtr(v bool) *bool { return &v }

// trafficKey 是流量提示节点的内部标记键，不进入编码输出。
const trafficKey = "__traffic__"

// MarkTraffic 标记该节点为用量提示节点。
func (n *Node) MarkTraffic() {
	if n.Raw == nil {
		n.Raw = map[string]any{}
	}
	n.Raw[trafficKey] = true
}

// WireRaw 返回可进入编码输出的原始字段副本，内部标记键（双下划线前缀）被剔除。
func (n *Node) WireRaw() map[string]any {
	if n.Raw == nil {
		return nil
	}
	out := make(map[string]any, len(n.Raw))
	for key, value := range n.Raw {
		if strings.HasPrefix(key, "__") {
			continue
		}
		out[key] = value
	}
	return out
}

// IsTraffic 判断节点是否为用量提示节点。
func (n *Node) IsTraffic() bool {
	if n.Raw == nil {
		return false
	}
	value, ok := n.Raw[trafficKey].(bool)
	return ok && value
}
