package justmysocks

import (
	"encoding/base64"
	"strings"
)

// decodeBase64Loose 去除空白后尝试标准与 URL 安全两种 base64 解码，并自动补齐 '='。
// 返回解码后的文本与是否成功；失败时返回空串与 false。
func decodeBase64Loose(input string) (string, bool) {
	clean := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\r', '\n':
			return -1
		default:
			return r
		}
	}, input)
	if clean == "" {
		return "", false
	}
	padded := padBase64(clean)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding} {
		if decoded, err := enc.DecodeString(padded); err == nil {
			return string(decoded), true
		}
	}
	return "", false
}

// padBase64 将字符串长度补齐至 4 的整数倍，便于严格解码器接受。
func padBase64(s string) string {
	if rem := len(s) % 4; rem != 0 {
		return s + strings.Repeat("=", 4-rem)
	}
	return s
}
