// Package encode 将统一节点模型编码为 v2ray 或 clash 订阅正文。
package encode

import (
	"encoding/base64"
	"strings"

	"jmsproxy/internal/model"
	"jmsproxy/internal/protocol"
)

// V2Ray 输出整体标准 base64（带 '=' 填充）包裹的 v2ray 订阅正文。
func V2Ray(nodes []*model.Node) (string, error) {
	lines := make([]string, 0, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		link, err := protocol.BuildLink(node)
		if err != nil {
			continue
		}
		lines = append(lines, link)
	}
	plain := strings.Join(lines, "\n")
	return base64.StdEncoding.EncodeToString([]byte(plain)), nil
}
