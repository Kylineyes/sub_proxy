package common

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"jmsproxy/internal/mask"
)

// Fetch 发起 GET 请求取回订阅正文，错误信息整体经凭证脱敏。
func Fetch(ctx context.Context, client *http.Client, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("%s", mask.Credentials(err.Error()))
	}
	resp, err := client.Do(req)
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
