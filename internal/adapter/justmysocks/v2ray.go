package justmysocks

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"jmsproxy/internal/model"
)

// ParseV2Ray 解析 base64 包裹（亦兼容明文）的 v2ray 链接列表。
func ParseV2Ray(body string) (*model.Subscription, error) {
	text, ok := decodeBase64Loose(body)
	if !ok {
		text = strings.TrimSpace(body)
	}
	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("v2ray 订阅内容为空")
	}
	nodes := make([]*model.Node, 0)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		node, ok := parseLink(line)
		if !ok {
			continue // 坏行或未知协议跳过，不中断整批解析，也不输出行内容
		}
		nodes = append(nodes, node)
	}
	return &model.Subscription{
		Format:    model.FormatV2Ray,
		FetchedAt: time.Now(),
		Nodes:     nodes,
	}, nil
}

// parseLink 按协议前缀分派单行链接解析。
func parseLink(line string) (*model.Node, bool) {
	switch {
	case strings.HasPrefix(line, "ss://"):
		return parseSS(line)
	case strings.HasPrefix(line, "vless://"):
		return parseVLESS(line)
	default:
		return nil, false
	}
}

// parseSS 解析 ss 链接，兼容 SIP002 userinfo 与旧式整体 base64 两种写法。
func parseSS(line string) (*model.Node, bool) {
	rest := strings.TrimPrefix(line, "ss://")
	name := ""
	if idx := strings.Index(rest, "#"); idx >= 0 {
		name = pathUnescape(rest[idx+1:])
		rest = rest[:idx]
	}
	if idx := strings.Index(rest, "?"); idx >= 0 {
		rest = rest[:idx]
	}
	method, password, server, port, ok := splitSSBody(rest)
	if !ok {
		return nil, false
	}
	return &model.Node{
		Name:     name,
		Protocol: "ss",
		Server:   server,
		Port:     port,
		Credentials: model.Credentials{
			Cipher:   model.StringPtr(method),
			Password: model.StringPtr(password),
		},
	}, true
}

// splitSSBody 拆分 ss 主体，返回加密方式、密码、服务器与端口。
func splitSSBody(body string) (method, password, server string, port uint16, ok bool) {
	if idx := strings.LastIndex(body, "@"); idx >= 0 {
		method, password, ok = splitCredential(decodeUserInfo(body[:idx]))
		if !ok {
			return "", "", "", 0, false
		}
		server, port, ok = splitHostPort(body[idx+1:])
		return
	}
	decoded, okDecode := decodeBase64Loose(body)
	if !okDecode {
		return "", "", "", 0, false
	}
	idx := strings.LastIndex(decoded, "@")
	if idx < 0 {
		return "", "", "", 0, false
	}
	method, password, ok = splitCredential(decoded[:idx])
	if !ok {
		return "", "", "", 0, false
	}
	server, port, ok = splitHostPort(decoded[idx+1:])
	return
}

// decodeUserInfo 优先按 base64 还原 userinfo，否则按百分号编码还原为明文。
func decodeUserInfo(userinfo string) string {
	if decoded, ok := decodeBase64Loose(userinfo); ok && strings.Contains(decoded, ":") {
		return decoded
	}
	return pathUnescape(userinfo)
}

// parseVLESS 解析 vless 链接，query 参数键统一小写后映射到模型。
func parseVLESS(line string) (*model.Node, bool) {
	rest := strings.TrimPrefix(line, "vless://")
	name := ""
	if idx := strings.Index(rest, "#"); idx >= 0 {
		name = pathUnescape(rest[idx+1:])
		rest = rest[:idx]
	}
	rawQuery := ""
	if idx := strings.Index(rest, "?"); idx >= 0 {
		rawQuery = rest[idx+1:]
		rest = rest[:idx]
	}
	at := strings.LastIndex(rest, "@")
	if at <= 0 {
		return nil, false
	}
	server, port, ok := splitHostPort(rest[at+1:])
	if !ok {
		return nil, false
	}
	node := &model.Node{
		Name:        name,
		Protocol:    "vless",
		Server:      server,
		Port:        port,
		Credentials: model.Credentials{UUID: model.StringPtr(rest[:at])},
	}
	applyVLESSQuery(node, rawQuery)
	return node, true
}

// applyVLESSQuery 将 query 参数映射到模型，未识别的键放入 Raw。
func applyVLESSQuery(node *model.Node, rawQuery string) {
	if rawQuery == "" {
		return
	}
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return
	}
	params := make(map[string]string, len(values))
	for key, list := range values {
		if len(list) == 0 {
			continue
		}
		params[strings.ToLower(key)] = list[0]
	}
	// 先处理 security，保证 TLS.Enabled 结果不受 map 遍历顺序影响。
	if v, ok := params["security"]; ok {
		applySecurity(node, v)
	}
	if v, ok := params["sni"]; ok {
		ensureTLS(node).SNI = model.StringPtr(v)
	}
	if v, ok := params["fp"]; ok {
		ensureTLS(node).Fingerprint = model.StringPtr(v)
	}
	if v, ok := params["pbk"]; ok {
		ensureReality(node).PublicKey = model.StringPtr(v)
	}
	if v, ok := params["sid"]; ok {
		ensureReality(node).ShortID = model.StringPtr(v)
	}
	if v, ok := params["flow"]; ok {
		node.Flow = model.StringPtr(v)
	}
	if v, ok := params["type"]; ok {
		node.Transport = &model.Transport{Type: model.StringPtr(v)}
	}
	if node.TLS != nil && node.TLS.Enabled == nil {
		node.TLS.Enabled = model.BoolPtr(true)
	}
	// 模型无加密字段，encryption 与其余未知参数一并存入 Raw，供编码往返使用。
	handled := map[string]bool{
		"security": true, "sni": true, "fp": true, "pbk": true,
		"sid": true, "flow": true, "type": true,
	}
	raw := make(map[string]any)
	for key, value := range params {
		if handled[key] {
			continue
		}
		raw[key] = value
	}
	if len(raw) > 0 {
		node.Raw = raw
	}
}

// applySecurity 依据 security 参数设置 TLS 启用状态。
func applySecurity(node *model.Node, security string) {
	tls := ensureTLS(node)
	switch strings.ToLower(security) {
	case "tls", "reality":
		tls.Enabled = model.BoolPtr(true)
	default:
		tls.Enabled = model.BoolPtr(false)
	}
}

// ensureTLS 按需创建并返回 TLS 配置。
func ensureTLS(node *model.Node) *model.TLSConfig {
	if node.TLS == nil {
		node.TLS = &model.TLSConfig{}
	}
	return node.TLS
}

// ensureReality 按需创建并返回 REALITY 配置。
func ensureReality(node *model.Node) *model.Reality {
	tls := ensureTLS(node)
	if tls.Reality == nil {
		tls.Reality = &model.Reality{}
	}
	return tls.Reality
}

// splitCredential 以首个冒号拆分「加密方式:密码」。
func splitCredential(cred string) (string, string, bool) {
	idx := strings.Index(cred, ":")
	if idx <= 0 {
		return "", "", false
	}
	return cred[:idx], cred[idx+1:], true
}

// splitHostPort 以最后一个冒号拆分主机与端口，兼容方括号包裹的 IPv6。
func splitHostPort(hostport string) (string, uint16, bool) {
	hostport = strings.TrimSpace(hostport)
	idx := strings.LastIndex(hostport, ":")
	if idx <= 0 || idx == len(hostport)-1 {
		return "", 0, false
	}
	host := strings.Trim(hostport[:idx], "[]")
	portNum, err := strconv.ParseUint(hostport[idx+1:], 10, 16)
	if err != nil {
		return "", 0, false
	}
	return host, uint16(portNum), true
}

// pathUnescape 对片段做百分号解码，失败时原样返回。
func pathUnescape(s string) string {
	if out, err := url.PathUnescape(s); err == nil {
		return out
	}
	return s
}
