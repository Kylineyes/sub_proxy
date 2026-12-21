// Package encode 将统一节点模型编码为 v2ray 或 clash 订阅正文。
package encode

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"jmsproxy/internal/model"
)

// vlessFixedKeys 是 vless 链接固定输出的参数键，其余 Raw 键按字典序追加。
var vlessFixedKeys = map[string]bool{
	"encryption": true, "flow": true, "security": true, "sni": true,
	"fp": true, "pbk": true, "sid": true, "type": true,
}

// V2Ray 输出整体标准 base64（带 '=' 填充）包裹的 v2ray 订阅正文。
func V2Ray(nodes []*model.Node) (string, error) {
	lines := make([]string, 0, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		link, ok := buildV2RayLink(node)
		if !ok {
			continue
		}
		lines = append(lines, link)
	}
	plain := strings.Join(lines, "\n")
	return base64.StdEncoding.EncodeToString([]byte(plain)), nil
}

// buildV2RayLink 按协议生成单条链接，未知协议返回 false。
func buildV2RayLink(node *model.Node) (string, bool) {
	switch strings.ToLower(node.Protocol) {
	case "ss":
		return buildSSLink(node)
	case "vless":
		return buildVLESSLink(node)
	default:
		return "", false
	}
}

// buildSSLink 生成 ss 链接：无填充 base64('method:password@server:port') + '#' + 名称。
func buildSSLink(node *model.Node) (string, bool) {
	if node.Credentials.Cipher == nil || node.Credentials.Password == nil {
		return "", false
	}
	plain := fmt.Sprintf("%s:%s@%s:%d", *node.Credentials.Cipher, *node.Credentials.Password, node.Server, node.Port)
	encoded := base64.StdEncoding.EncodeToString([]byte(plain))
	encoded = strings.TrimRight(encoded, "=")
	return "ss://" + encoded + "#" + node.Name, true
}

// buildVLESSLink 生成 vless 链接，fragment 名称做百分号编码。
func buildVLESSLink(node *model.Node) (string, bool) {
	if node.Credentials.UUID == nil {
		return "", false
	}
	link := fmt.Sprintf("vless://%s@%s:%d", *node.Credentials.UUID, node.Server, node.Port)
	if query := buildVLESSQuery(node); query != "" {
		link += "?" + query
	}
	return link + "#" + url.QueryEscape(node.Name), true
}

// buildVLESSQuery 按固定参数序拼接 query，再追加 Raw 其余参数（字典序）。
func buildVLESSQuery(node *model.Node) string {
	pairs := make([]string, 0, 10)
	add := func(key, value string) {
		pairs = append(pairs, key+"="+url.QueryEscape(value))
	}
	encryption := "none"
	if v, ok := rawString(node.Raw, "encryption"); ok {
		encryption = v
	}
	add("encryption", encryption)
	if node.Flow != nil {
		add("flow", *node.Flow)
	}
	if node.TLS != nil {
		if node.TLS.Reality != nil {
			add("security", "reality")
		} else if node.TLS.Enabled != nil && *node.TLS.Enabled {
			add("security", "tls")
		}
		if node.TLS.SNI != nil {
			add("sni", *node.TLS.SNI)
		}
		if node.TLS.Fingerprint != nil {
			add("fp", *node.TLS.Fingerprint)
		}
		if node.TLS.Reality != nil {
			if node.TLS.Reality.PublicKey != nil {
				add("pbk", *node.TLS.Reality.PublicKey)
			}
			if node.TLS.Reality.ShortID != nil {
				add("sid", *node.TLS.Reality.ShortID)
			}
		}
	}
	if node.Transport != nil && node.Transport.Type != nil {
		add("type", *node.Transport.Type)
	}
	raw := node.WireRaw()
	keys := make([]string, 0, len(raw))
	for key := range raw {
		if !vlessFixedKeys[key] {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		add(key, toParamString(raw[key]))
	}
	return strings.Join(pairs, "&")
}

// rawString 从 Raw 中读取字符串值。
func rawString(raw map[string]any, key string) (string, bool) {
	if raw == nil {
		return "", false
	}
	v, ok := raw[key]
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

// toParamString 将 Raw 值转为 query 参数文本。
func toParamString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}
