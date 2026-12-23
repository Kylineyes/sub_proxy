package common

import "strings"

// ParseOptions 控制通用解析的协议过滤与不支持协议的处理方式。
type ParseOptions struct {
	// Protocols 是允许保留的协议名集合；为空表示不过滤。
	Protocols map[string]struct{}
	// DropUnsupported 为 true 时丢弃协议层不支持的节点。
	DropUnsupported bool
	// OnUnsupported 在遇到协议层不支持且未被过滤的节点时回调。
	OnUnsupported func(protocol string)
}

// allow 判断协议是否通过过滤器。
func (o ParseOptions) allow(name string) bool {
	if len(o.Protocols) == 0 {
		return true
	}
	_, ok := o.Protocols[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

// unsupported 上报被保留但不支持的协议。
func (o ParseOptions) unsupported(name string) {
	if o.OnUnsupported != nil {
		o.OnUnsupported(name)
	}
}
