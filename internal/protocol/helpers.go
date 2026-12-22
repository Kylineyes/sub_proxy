package protocol

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// decodeBase64Loose 容错解码：去除空白并自动补足填充符。
func decodeBase64Loose(raw string) (string, bool) {
	compact := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\n', '\r', '\t':
			return -1
		default:
			return r
		}
	}, raw)
	if compact == "" {
		return "", false
	}
	for _, encoding := range []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding,
		base64.URLEncoding, base64.RawURLEncoding,
	} {
		if decoded, err := encoding.DecodeString(compact); err == nil {
			return string(decoded), true
		}
	}
	if pad := len(compact) % 4; pad != 0 {
		compact += strings.Repeat("=", 4-pad)
	}
	decoded, err := base64.StdEncoding.DecodeString(compact)
	if err != nil {
		return "", false
	}
	return string(decoded), true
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
