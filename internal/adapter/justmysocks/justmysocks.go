// Package justmysocks 实现 justmysocks 站点族的订阅抓取与解析。
package justmysocks

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"jmsproxy/internal/adapter"
	"jmsproxy/internal/mask"
	"jmsproxy/internal/model"
)

// TypeName 是该 adapter 的类型标识。
const TypeName = "justmysocks"

// defaultTimeout 是默认的 HTTP 请求超时时长。
const defaultTimeout = 30 * time.Second

// impl 是 adapter 的具体实现，仅持有一个可注入的 HTTP 客户端。
type impl struct {
	client *http.Client
}

// New 创建 adapter 实例，client 为空时使用带默认超时的客户端。
func New(client *http.Client) adapter.Adapter {
	if client == nil {
		client = &http.Client{Timeout: defaultTimeout}
	}
	return &impl{client: client}
}

// Type 返回 adapter 类型标识。
func (i *impl) Type() string { return TypeName }

// Fetch 发起 GET 请求取回订阅正文；所有错误信息整体经凭证脱敏后再返回。
func (i *impl) Fetch(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("%s", mask.Credentials(err.Error()))
	}
	resp, err := i.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("%s", mask.Credentials(err.Error()))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("%s", mask.Credentials(err.Error()))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("上游返回状态码 %d（%s）", resp.StatusCode, mask.Credentials(url))
	}
	return string(body), nil
}

// Parse 探测订阅格式并解析为统一订阅结构。
func (i *impl) Parse(body string) (*model.Subscription, error) {
	return Parse(body)
}

// Parse 探测订阅格式：base64 解码后含 "://" 判为 v2ray，含 "proxies:" 判为 clash。
func Parse(body string) (*model.Subscription, error) {
	if decoded, ok := decodeBase64Loose(body); ok && strings.Contains(decoded, "://") {
		return ParseV2Ray(body)
	}
	if strings.Contains(body, "proxies:") {
		return ParseClash(body)
	}
	if strings.Contains(body, "://") {
		return ParseV2Ray(body)
	}
	return nil, fmt.Errorf("无法识别的订阅格式")
}
