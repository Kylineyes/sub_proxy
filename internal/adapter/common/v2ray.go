package common

import (
	"fmt"
	"strings"
	"time"

	"jmsproxy/internal/model"
	"jmsproxy/internal/protocol"
)

// ParseV2Ray 解析 base64 包裹（亦兼容明文）的 v2ray 链接列表。
func ParseV2Ray(body string) (*model.Subscription, error) {
	return ParseV2RayWithOptions(body, ParseOptions{})
}

// ParseV2RayWithOptions 按解析选项解析 v2ray 链接列表。
func ParseV2RayWithOptions(body string, options ParseOptions) (*model.Subscription, error) {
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
		scheme := strings.ToLower(strings.TrimSpace(strings.SplitN(line, "://", 2)[0]))
		if !options.allow(scheme) {
			continue
		}
		if _, supported := protocol.Normalize(scheme); !supported && options.DropUnsupported {
			options.unsupported(scheme)
			continue
		}
		node, err := protocol.ParseLink(line)
		if err != nil {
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
