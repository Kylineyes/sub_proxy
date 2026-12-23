// Package oneclash 实现 oneclash 站点的订阅抓取与解析。
// 通用 v2ray/clash 解析由 internal/adapter/common 提供，协议覆盖范围由 protocol 层决定。
package oneclash

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"jmsproxy/internal/adapter"
	"jmsproxy/internal/adapter/common"
	"jmsproxy/internal/config"
	"jmsproxy/internal/model"
)

// TypeName 是该 adapter 的类型标识。
const TypeName = "oneclash"

type impl struct {
	client       *http.Client
	parseOptions common.ParseOptions
}

// Options 是 oneclash adapter 的实例参数。
type Options struct {
	// Protocols 为协议白名单；为空表示不过滤。
	Protocols []string `yaml:"protocols"`
}

// New 创建 adapter 实例，client 为空时使用带超时的默认客户端。
func New(client *http.Client) adapter.Adapter {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return &impl{
		client:       client,
		parseOptions: common.ParseOptions{DropUnsupported: true},
	}
}

// Factory 按配置构造 oneclash adapter，并校验 options。
func Factory(cfg config.Adapter) (adapter.Adapter, error) {
	var options Options
	if err := cfg.DecodeOptions(&options); err != nil {
		return nil, fmt.Errorf("解析 oneclash options 失败: %w", err)
	}
	allowed := map[string]struct{}{}
	for _, name := range options.Protocols {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			return nil, fmt.Errorf("oneclash options.protocols 含空值")
		}
		allowed[name] = struct{}{}
	}
	return &impl{
		client:       &http.Client{Timeout: 30 * time.Second},
		parseOptions: common.ParseOptions{Protocols: allowed, DropUnsupported: true},
	}, nil
}

func (i *impl) Type() string { return TypeName }

// Fetch 发起 GET 请求取回订阅正文。
func (i *impl) Fetch(ctx context.Context, url string) (string, error) {
	return common.Fetch(ctx, i.client, url)
}

// Parse 复用通用解析入口，并按协议过滤器保留节点。
func (i *impl) Parse(body string) (*model.Subscription, error) {
	options := i.parseOptions
	options.OnUnsupported = func(name string) {
		slog.Default().Error("oneclash 协议不支持", "protocol", name)
	}
	return common.ParseWithOptions(body, options)
}
