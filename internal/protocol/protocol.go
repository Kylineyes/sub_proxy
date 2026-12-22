// Package protocol 集中管理节点协议类型与链接编解码实现。
package protocol

import (
	"fmt"
	"sort"
	"strings"

	"jmsproxy/internal/model"
)

// Protocol 是节点协议类型，与模型层保持一致。
type Protocol = model.Protocol

const (
	// SS 表示 Shadowsocks 协议。
	SS = model.ProtocolSS
	// VLESS 表示 VLESS 协议。
	VLESS = model.ProtocolVLESS
)

// Codec 定义单一协议在 v2ray 链接层面的解析与生成能力。
type Codec interface {
	// Protocol 返回该编解码器对应的协议。
	Protocol() Protocol
	// Parse 解析一条协议链接。
	Parse(line string) (*model.Node, error)
	// Build 将节点生成一条协议链接。
	Build(node *model.Node) (string, error)
}

var codecs = map[Protocol]Codec{}

// Register 注册协议编解码器；协议为空或重复注册时返回错误。
func Register(codec Codec) error {
	if codec == nil {
		return fmt.Errorf("协议编解码器不能为空")
	}
	name := codec.Protocol()
	if name == "" {
		return fmt.Errorf("协议名称不能为空")
	}
	if _, ok := codecs[name]; ok {
		return fmt.Errorf("协议重复注册: %s", name)
	}
	codecs[name] = codec
	return nil
}

// CodecFor 按协议取回编解码器。
func CodecFor(name Protocol) (Codec, bool) {
	codec, ok := codecs[name]
	return codec, ok
}

// Normalize 将外部写法归一化为协议常量，未知协议返回 false。
func Normalize(raw string) (Protocol, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "ss", "shadowsocks":
		return SS, true
	case "vless":
		return VLESS, true
	default:
		return "", false
	}
}

// ParseLink 按链接 scheme 分派到对应协议编解码器。
func ParseLink(line string) (*model.Node, error) {
	idx := strings.Index(line, "://")
	if idx <= 0 {
		return nil, fmt.Errorf("链接缺少协议前缀")
	}
	name, ok := Normalize(line[:idx])
	if !ok {
		return nil, fmt.Errorf("不支持的协议: %s", line[:idx])
	}
	codec, ok := CodecFor(name)
	if !ok {
		return nil, fmt.Errorf("协议未注册编解码器: %s", name)
	}
	return codec.Parse(line)
}

// BuildLink 按节点协议生成链接。
func BuildLink(node *model.Node) (string, error) {
	if node == nil {
		return "", fmt.Errorf("节点不能为空")
	}
	name, ok := Normalize(string(node.Protocol))
	if !ok {
		return "", fmt.Errorf("不支持的协议: %s", node.Protocol)
	}
	codec, ok := CodecFor(name)
	if !ok {
		return "", fmt.Errorf("协议未注册编解码器: %s", name)
	}
	return codec.Build(node)
}

// Supported 返回已注册协议列表，按名称排序。
func Supported() []Protocol {
	out := make([]Protocol, 0, len(codecs))
	for name := range codecs {
		out = append(out, name)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
