// Package justmysocks 实现 justmysocks 站点族的订阅抓取与解析。
package justmysocks

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"jmsproxy/internal/adapter"
	"jmsproxy/internal/adapter/common"
	"jmsproxy/internal/config"
	"jmsproxy/internal/model"
)

// TypeName 是该 adapter 的类型标识。
const TypeName = "justmysocks"

// defaultTimeout 是默认的 HTTP 请求超时时长。
const defaultTimeout = 30 * time.Second

type impl struct {
	client *http.Client
}

// Options 是 justmysocks adapter 的实例参数。
type Options struct{}

// New 创建 adapter 实例，client 为空时使用带默认超时的客户端。
func New(client *http.Client) adapter.Adapter {
	return newWithOptions(client, Options{})
}

func newWithOptions(client *http.Client, options Options) adapter.Adapter {
	if client == nil {
		client = &http.Client{Timeout: defaultTimeout}
	}
	return &impl{client: client}
}

// Factory 按配置构造 justmysocks adapter，并校验 options。
func Factory(cfg config.Adapter) (adapter.Adapter, error) {
	var options Options
	if err := cfg.DecodeOptions(&options); err != nil {
		return nil, fmt.Errorf("解析 justmysocks options 失败: %w", err)
	}
	return newWithOptions(nil, options), nil
}

func (i *impl) Type() string { return TypeName }

// Fetch 发起 GET 请求取回订阅正文。
func (i *impl) Fetch(ctx context.Context, url string) (string, error) {
	return common.Fetch(ctx, i.client, url)
}

// Parse 探测订阅格式并解析为统一订阅结构。
func (i *impl) Parse(body string) (*model.Subscription, error) {
	return common.Parse(body)
}
