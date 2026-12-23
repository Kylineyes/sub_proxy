package oneclash

import (
	"bytes"
	"encoding/base64"
	"log/slog"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"jmsproxy/internal/config"
	"jmsproxy/internal/model"
)

func v2rayBody() string {
	line := "ss://" + base64.RawStdEncoding.EncodeToString([]byte("aes-256-gcm:pass@192.0.2.1:8388")) + "#n1"
	return base64.StdEncoding.EncodeToString([]byte(line))
}

func v2rayMixedBody() string {
	ss := "ss://" + base64.RawStdEncoding.EncodeToString([]byte("aes-256-gcm:pass@192.0.2.1:8388")) + "#n1"
	vless := "vless://uuid@192.0.2.2:443?security=tls&type=tcp#n2"
	return base64.StdEncoding.EncodeToString([]byte(strings.Join([]string{ss, vless}, "\n")))
}

func TestTypeAndParseV2Ray(t *testing.T) {
	ad := New(nil)
	if ad.Type() != "oneclash" {
		t.Fatalf("类型 = %q", ad.Type())
	}
	sub, err := ad.Parse(v2rayBody())
	if err != nil {
		t.Fatalf("解析 v2ray 失败: %v", err)
	}
	if sub.Format != model.FormatV2Ray || len(sub.Nodes) != 1 || sub.Nodes[0].Name != "n1" {
		t.Fatalf("v2ray 解析结果异常: %+v", sub)
	}
}

func TestParseClash(t *testing.T) {
	body := `proxies:
  - name: n1
    type: ss
    server: 192.0.2.1
    port: 8388
    cipher: aes-256-gcm
    password: pass
`
	sub, err := New(nil).Parse(body)
	if err != nil {
		t.Fatalf("解析 clash 失败: %v", err)
	}
	if sub.Format != model.FormatClash || len(sub.Nodes) != 1 {
		t.Fatalf("clash 解析结果异常: %+v", sub)
	}
}

func TestFactoryProtocolFilter(t *testing.T) {
	var node yaml.Node
	if err := yaml.Unmarshal([]byte("protocols:\n  - ss\n"), &node); err != nil {
		t.Fatalf("构造 options 失败: %v", err)
	}
	ad, err := Factory(config.Adapter{Name: "oneclash", Type: "oneclash", Options: node})
	if err != nil {
		t.Fatalf("构造 adapter 失败: %v", err)
	}
	sub, err := ad.Parse(v2rayMixedBody())
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(sub.Nodes) != 1 || sub.Nodes[0].Protocol != model.ProtocolSS {
		t.Fatalf("协议过滤结果异常: %+v", sub.Nodes)
	}
}
func unsupportedBody() string {
	ss := "ss://" + base64.RawStdEncoding.EncodeToString([]byte("aes-256-gcm:pass@192.0.2.1:8388")) + "#n1"
	trojan := "trojan://pass@192.0.2.3:443?security=tls#n2"
	return base64.StdEncoding.EncodeToString([]byte(strings.Join([]string{ss, trojan}, "\n")))
}

func TestUnsupportedProtocolLogged(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelError})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	ad, err := Factory(config.Adapter{Name: "oneclash", Type: "oneclash"})
	if err != nil {
		t.Fatalf("构造 adapter 失败: %v", err)
	}
	sub, err := ad.Parse(unsupportedBody())
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(sub.Nodes) != 1 {
		t.Fatalf("仅应保留 ss 节点: %+v", sub.Nodes)
	}
	if !strings.Contains(buf.String(), "oneclash 协议不支持") || !strings.Contains(buf.String(), "trojan") {
		t.Fatalf("未记录不支持协议日志: %q", buf.String())
	}
}

func TestUnsupportedProtocolFilteredNoLog(t *testing.T) {
	var node yaml.Node
	if err := yaml.Unmarshal([]byte("protocols:\n  - ss\n"), &node); err != nil {
		t.Fatalf("构造 options 失败: %v", err)
	}
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelError})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	ad, err := Factory(config.Adapter{Name: "oneclash", Type: "oneclash", Options: node})
	if err != nil {
		t.Fatalf("构造 adapter 失败: %v", err)
	}
	sub, err := ad.Parse(unsupportedBody())
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(sub.Nodes) != 1 {
		t.Fatalf("仅应保留 ss 节点: %+v", sub.Nodes)
	}
	if buf.Len() != 0 {
		t.Fatalf("已过滤协议不应记录错误: %q", buf.String())
	}
}
