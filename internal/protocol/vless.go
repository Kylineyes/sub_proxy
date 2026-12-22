package protocol

import (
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

// vlessCodec 实现 VLESS 链接的解析与生成。
type vlessCodec struct{}

func (vlessCodec) Protocol() Protocol { return VLESS }

// Parse 解析 vless 链接，query 参数键统一小写后映射到模型。
func (vlessCodec) Parse(line string) (*model.Node, error) {
	if !strings.HasPrefix(strings.ToLower(line), "vless://") {
		return nil, fmt.Errorf("不是 vless 链接")
	}
	rest := line[strings.Index(line, "://")+3:]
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
		return nil, fmt.Errorf("vless 链接缺少用户标识")
	}
	server, port, ok := splitHostPort(rest[at+1:])
	if !ok {
		return nil, fmt.Errorf("vless 链接主机或端口非法")
	}
	node := &model.Node{
		Name:        name,
		Protocol:    VLESS,
		Server:      server,
		Port:        port,
		Credentials: model.Credentials{UUID: model.StringPtr(rest[:at])},
	}
	applyVLESSQuery(node, rawQuery)
	return node, nil
}

// Build 生成 vless 链接，fragment 名称做百分号编码。
func (vlessCodec) Build(node *model.Node) (string, error) {
	if node.Credentials.UUID == nil {
		return "", fmt.Errorf("vless 节点缺少 UUID")
	}
	link := fmt.Sprintf("vless://%s@%s:%d", *node.Credentials.UUID, node.Server, node.Port)
	if query := buildVLESSQuery(node); query != "" {
		link += "?" + query
	}
	return link + "#" + url.QueryEscape(node.Name), nil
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

func init() {
	if err := Register(vlessCodec{}); err != nil {
		panic(err)
	}
}
