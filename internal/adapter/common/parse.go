// Package common 提供 adapter 共用的订阅抓取与解析能力。
package common

import (
	"fmt"
	"strings"

	"jmsproxy/internal/model"
)

// Parse 探测订阅格式并解析为统一订阅结构。
func Parse(body string) (*model.Subscription, error) {
	return ParseWithOptions(body, ParseOptions{})
}

// ParseWithOptions 按给定解析选项探测格式并解析。
func ParseWithOptions(body string, options ParseOptions) (*model.Subscription, error) {
	if decoded, ok := decodeBase64Loose(body); ok && strings.Contains(decoded, "://") {
		return ParseV2RayWithOptions(body, options)
	}
	if strings.Contains(body, "proxies:") {
		return ParseClashWithOptions(body, options)
	}
	if strings.Contains(body, "://") {
		return ParseV2RayWithOptions(body, options)
	}
	return nil, fmt.Errorf("无法识别的订阅格式")
}
