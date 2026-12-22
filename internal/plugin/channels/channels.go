// Package channels 实现按通道信息生成展示名的插件。
//
// 展示名格式为「服务名|所在地|费率+系数|通道备注」，缺项按规则省略：
//   - 服务名取节点名最后一个 @ 之后的主机第一段，再截取尾部 s+数字（c50s1 → s1）；
//   - 所在地在国家与城市都有时为「国家·城市」，域名查不到位置时写「域名，地址未知」，
//     IP 且无位置时整段省略；
//   - 计费系数与通道备注仅在通道命中且字段非空时追加；取不到服务名时保留原名。
package channels

import (
	"context"
	"net"
	"regexp"
	"strings"

	"jmsproxy/internal/config"
	"jmsproxy/internal/model"
	"jmsproxy/internal/plugin"
)

const (
	// nameSeparator 是展示名各段之间的分隔符。
	nameSeparator = "|"
	// unknownDomain 是域名地址查不到位置时的固定文案。
	unknownDomain = "域名，地址未知"
	// locationSeparator 分隔国家与城市。
	locationSeparator = "·"
)

// channelTail 从服务器标识尾部截取通道段，如 c50s1 → s1、c50s801 → s801。
var channelTail = regexp.MustCompile(`s[0-9]+$`)

// ratePrefix 是费率段前缀。
const ratePrefix = "费率"

// impl 保存按名称索引的通道表。
type impl struct {
	channels map[string]config.Channel
}

// New 将 cfg.Channels 转为 map[name]config.Channel 并构造插件。
func New(cfg config.Plugin) (plugin.Plugin, error) {
	table := make(map[string]config.Channel, len(cfg.Channels))
	for _, ch := range cfg.Channels {
		table[ch.Name] = ch
	}
	return &impl{channels: table}, nil
}

// Name 返回插件名，须与配置中的 channels 保持一致。
func (p *impl) Name() string { return "channels" }

// Apply 为每个节点重写展示名，返回入参原切片。
func (p *impl) Apply(ctx context.Context, pc plugin.Context, in []*model.Node) ([]*model.Node, error) {
	for _, node := range in {
		if node == nil || node.IsTraffic() {
			continue
		}
		oldName := node.Name
		newName := p.displayName(node, pc.Session)
		node.Name = newName
		pc.Session.AddRename(oldName, newName)
	}
	return in, nil
}

// displayName 依据原始名称、Geo 与通道表拼出展示名。
func (p *impl) displayName(node *model.Node, session *plugin.Session) string {
	id, ok := serverID(node.Name, node.Server)
	if !ok {
		return node.Name
	}
	service := channelTail.FindString(id)
	if service == "" {
		service = id
	}
	location, hasLocation := locate(node, session)
	parts := []string{service}
	if hasLocation {
		parts = append(parts, location)
	}
	if channel, hit := p.channels[service]; hit {
		if rate := trimmedValue(channel.Rate); rate != "" {
			parts = append(parts, ratePrefix+rate)
		}
		if note := trimmedValue(channel.Note); note != "" {
			parts = append(parts, note)
		}
	}
	return strings.Join(parts, nameSeparator)
}

// trimmedValue 返回去空白后的指针值，空指针或全空白视为缺省。
func trimmedValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

// locate 计算所在地段：国家与城市都有时为「国家·城市」；否则对域名给出固定文案；
// IP 且无位置信息时返回 false，表示省略该段。
func locate(node *model.Node, session *plugin.Session) (string, bool) {
	var country, city string
	if info, ok := session.GeoFor(node); ok {
		country = strings.TrimSpace(info.Country)
		city = strings.TrimSpace(info.City)
	}
	if country != "" && city != "" {
		return country + locationSeparator + city, true
	}
	if !isIPLiteral(node.Server) {
		return unknownDomain, true
	}
	return "", false
}

// serverID 取节点名最后一个 @ 之后的主机标识；无 @ 时回退到节点 Server。
// 去掉端口后取域名第一段；主机是 IP 字面量时直接返回 IP；取不到返回 false。
func serverID(name, server string) (string, bool) {
	authority := server
	if idx := strings.LastIndex(name, "@"); idx >= 0 {
		authority = name[idx+1:]
	}
	host := stripPort(strings.TrimSpace(authority))
	if host == "" {
		return "", false
	}
	if isIPLiteral(host) {
		return host, true
	}
	first := strings.SplitN(host, ".", 2)[0]
	if first == "" {
		return "", false
	}
	return first, true
}

// stripPort 去掉主机字符串中的端口，兼容 [IPv6]:port 与 IPv4:port 两种写法。
func stripPort(raw string) string {
	if strings.HasPrefix(raw, "[") {
		if end := strings.Index(raw, "]"); end >= 0 {
			return raw[1:end]
		}
		return raw
	}
	if idx := strings.LastIndex(raw, ":"); idx >= 0 && !strings.Contains(raw[:idx], ":") {
		return raw[:idx]
	}
	return raw
}

// isIPLiteral 判断地址是否为 IP 字面量，IPv6 允许带方括号。
func isIPLiteral(address string) bool {
	bare := strings.TrimSpace(address)
	if strings.HasPrefix(bare, "[") && strings.HasSuffix(bare, "]") {
		bare = bare[1 : len(bare)-1]
	}
	return net.ParseIP(bare) != nil
}
