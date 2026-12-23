package justmysocks

import (
	"jmsproxy/internal/adapter/common"
	"jmsproxy/internal/model"
)

// Parse 委托通用解析入口，保留包级调用方式。
func Parse(body string) (*model.Subscription, error) {
	return common.Parse(body)
}

// ParseWithOptions 委托通用解析入口。
func ParseWithOptions(body string, options common.ParseOptions) (*model.Subscription, error) {
	return common.ParseWithOptions(body, options)
}

// ParseV2Ray 委托通用 v2ray 解析。
func ParseV2Ray(body string) (*model.Subscription, error) {
	return common.ParseV2Ray(body)
}

// ParseClash 委托通用 clash 解析。
func ParseClash(body string) (*model.Subscription, error) {
	return common.ParseClash(body)
}
