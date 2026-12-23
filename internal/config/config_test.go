package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTemp(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("写入临时配置失败: %v", err)
	}
	return path
}

const validYAML = `
host: 127.0.0.1
port: 20010

adapters:
  - name: demo_v2ray
    type: justmysocks
    url: https://example.com/members/getsub.php?service=DEMO&id=DEMO
    sync_frequency: 600
    usage: https://example.com/members/getbwcounter.php?service=DEMO&id=DEMO
    options:
      protocols:
        - ss
  - name: demo_clash
    type: justmysocks
    url: https://example.com/members/getsub.php?service=DEMO&id=DEMO&format=clash

subscriptions:
  - name: demo
    access_tag: demo
    adapters:
      - demo_v2ray
      - demo_clash
    plugins:
      - ip_translate
      - channels

plugins:
  - name: ip_translate
    file: ./ip_translate.json
  - name: channels
    channels:
      - name: s1
        rate: "1x"
        note: NOTE

mapping:
  - etag: ETAG
    subscription: demo
    expired_at: "2099-12-31 23:59:59"

log:
  - name: default
    path: ./logs
    level: info
    file_count: 7
    file_size: 10485760
`

// docs 拼接多行 YAML，便于构造用例并保持单行长度受限。
func docs(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

// adapterLine 生成单行 adapter 字面量。
func adapterLine(name, url string) string {
	return "  - {name: " + name + ", type: t, url: \"" + url + "\"}"
}

// adapterUsageLine 生成带用量的单行 adapter 字面量。
func adapterUsageLine(name, url, usage string) string {
	return "  - {name: " + name + ", type: t, url: \"" + url + "\", usage: \"" + usage + "\"}"
}

// logLine 生成单行 log 字面量。
func logLine(level string) string {
	return "  - {name: default, path: ./logs, level: " + level + ", file_count: 1, file_size: 1}"
}

func TestLoadValid(t *testing.T) {
	cfg, err := Load(writeTemp(t, validYAML))
	if err != nil {
		t.Fatalf("期望加载成功，实际失败: %v", err)
	}
	if cfg.Port != 20010 || len(cfg.Adapters) != 2 || len(cfg.Subscriptions) != 1 {
		t.Fatalf("解析结果异常: %+v", cfg)
	}
	if cfg.GeoIP.BatchSize != 100 || cfg.GeoIP.CacheTTLHours != 168 {
		t.Fatalf("GeoIP 默认值未生效: %+v", cfg.GeoIP)
	}
	tags := cfg.AdapterAccessTag()
	if tags["demo_v2ray"] != "demo" || tags["demo_clash"] != "demo" {
		t.Fatalf("access_tag 解析异常: %+v", tags)
	}
	var options struct {
		Protocols []string `yaml:"protocols"`
	}
	if err := cfg.Adapters[0].DecodeOptions(&options); err != nil || len(options.Protocols) != 1 {
		t.Fatalf("adapter options 解析异常: %v %+v", err, options)
	}
}

// TestAdapterOptionsUnknownField 校验 options 中的未知字段会失败。
func TestAdapterOptionsUnknownField(t *testing.T) {
	body := strings.Replace(validYAML, "protocols:", "unknown:", 1)
	cfg, err := Load(writeTemp(t, body))
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	var options struct {
		Protocols []string `yaml:"protocols"`
	}
	if err := cfg.Adapters[0].DecodeOptions(&options); err == nil {
		t.Fatal("options 未知字段应返回错误")
	}
}

func TestLoadInvalid(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"端口为零", docs("host: h", "port: 0", "adapters: []", "log: []")},
		{"未知字段", docs("host: h", "port: 1", "unknown: true")},
		{"适配器重复", docs(
			"host: h", "port: 1", "adapters:",
			adapterLine("a", "https://e.com/x"),
			adapterLine("a", "https://e.com/y"),
			"subscriptions:",
			"  - {name: s, access_tag: t, adapters: [a]}",
			"log:", logLine("info"),
		)},
		{"订阅引用未知适配器", docs(
			"host: h", "port: 1", "adapters:", adapterLine("a", "https://e.com/x"),
			"subscriptions:", "  - {name: s, access_tag: t, adapters: [missing]}",
			"log:", logLine("info"),
		)},
		{"适配器被重复引用", docs(
			"host: h", "port: 1", "adapters:", adapterLine("a", "https://e.com/x"),
			"subscriptions:",
			"  - {name: s1, access_tag: t, adapters: [a]}",
			"  - {name: s2, access_tag: u, adapters: [a]}",
			"log:", logLine("info"),
		)},
		{"用量重复", docs(
			"host: h", "port: 1", "adapters:",
			adapterUsageLine("a", "https://e.com/x", "https://e.com/u"),
			adapterUsageLine("b", "https://e.com/y", "https://e.com/v"),
			"subscriptions:", "  - {name: s, access_tag: t, adapters: [a, b]}",
			"log:", logLine("info"),
		)},
		{"订阅引用未知插件", docs(
			"host: h", "port: 1", "adapters:", adapterLine("a", "https://e.com/x"),
			"subscriptions:", "  - {name: s, access_tag: t, adapters: [a], plugins: [missing]}",
			"log:", logLine("info"),
		)},
		{"映射引用未知订阅", docs(
			"host: h", "port: 1", "adapters:", adapterLine("a", "https://e.com/x"),
			"subscriptions:", "  - {name: s, access_tag: t, adapters: [a]}",
			"mapping:", "  - {etag: E, subscription: missing, expired_at: \"2099-12-31\"}",
			"log:", logLine("info"),
		)},
		{"日志级别非法", docs(
			"host: h", "port: 1", "adapters:", adapterLine("a", "https://e.com/x"),
			"subscriptions:", "  - {name: s, access_tag: t, adapters: [a]}",
			"log:", logLine("verbose"),
		)},
		{"映射过期格式非法", docs(
			"host: h", "port: 1", "adapters:", adapterLine("a", "https://e.com/x"),
			"subscriptions:", "  - {name: s, access_tag: t, adapters: [a]}",
			"mapping:", "  - {etag: E, subscription: s, expired_at: \"2099/12/31\"}",
			"log:", logLine("info"),
		)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Load(writeTemp(t, tc.body)); err == nil {
				t.Fatalf("期望校验失败，实际通过")
			}
		})
	}
}

func TestMappingExpiry(t *testing.T) {
	m := Mapping{Etag: "E", Subscription: "s", ExpiredAt: "2099-12-31"}
	expiry, err := m.Expiry()
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if expiry.Hour() != 23 || expiry.Minute() != 59 || expiry.Second() != 59 {
		t.Fatalf("仅日期应按当日 23:59:59 计: %v", expiry)
	}
}
