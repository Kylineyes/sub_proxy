package protocol

import (
	"encoding/base64"
	"fmt"
	"strings"

	"jmsproxy/internal/model"
)

// ssCodec 实现 Shadowsocks 链接的解析与生成。
type ssCodec struct{}

func (ssCodec) Protocol() Protocol { return SS }

// Parse 解析 ss 链接，兼容 SIP002 userinfo 与旧式整体 base64 两种写法。
func (ssCodec) Parse(line string) (*model.Node, error) {
	rest := line
	if idx := strings.Index(rest, "://"); idx >= 0 {
		rest = rest[idx+3:]
	}
	if !strings.HasPrefix(strings.ToLower(line), "ss://") {
		return nil, fmt.Errorf("不是 ss 链接")
	}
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
		return nil, fmt.Errorf("ss 链接主体非法")
	}
	return &model.Node{
		Name:     name,
		Protocol: SS,
		Server:   server,
		Port:     port,
		Credentials: model.Credentials{
			Cipher:   model.StringPtr(method),
			Password: model.StringPtr(password),
		},
	}, nil
}

// Build 生成 ss 链接：无填充 base64('method:password@server:port') + '#' + 名称。
func (ssCodec) Build(node *model.Node) (string, error) {
	if node.Credentials.Cipher == nil || node.Credentials.Password == nil {
		return "", fmt.Errorf("ss 节点缺少加密方式或密码")
	}
	plain := fmt.Sprintf("%s:%s@%s:%d", *node.Credentials.Cipher, *node.Credentials.Password,
		node.Server, node.Port)
	encoded := base64.StdEncoding.EncodeToString([]byte(plain))
	encoded = strings.TrimRight(encoded, "=")
	return "ss://" + encoded + "#" + node.Name, nil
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

func init() {
	if err := Register(ssCodec{}); err != nil {
		panic(err)
	}
}
