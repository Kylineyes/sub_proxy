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
    access_tag: demo
    sync_frequency: 600
    usage: https://example.com/members/getbwcounter.php?service=DEMO&id=DEMO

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
    access_tag: demo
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
func adapterLine(name, url, tag string) string {
	return "  - {name: " + name + ", type: t, url: \"" + url + "\", access_tag: " + tag + "}"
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
	if cfg.Port != 20010 || len(cfg.Adapters) != 1 || len(cfg.Log) != 1 {
		t.Fatalf("解析结果异常: %+v", cfg)
	}
	if cfg.GeoIP.BatchSize != 100 || cfg.GeoIP.CacheTTLHours != 168 {
		t.Fatalf("GeoIP 默认值未生效: %+v", cfg.GeoIP)
	}
}

func TestLoadInvalid(t *testing.T) {
	head := []string{"host: h", "port: 1"}
	cases := []struct {
		name string
		body string
	}{
		{"端口为零", docs("host: h", "port: 0", "adapters: []", "log: []")},
		{"未知字段", docs("host: h", "port: 1", "unknown: true")},
		{"适配器重复", docs(
			head[0], head[1], "adapters:",
			adapterLine("a", "https://e.com/x", "x"),
			adapterLine("a", "https://e.com/y", "x"),
			"log:", logLine("info"),
		)},
		{"用量重复", docs(
			head[0], head[1], "adapters:",
			"  - {name: a, type: t, url: \"https://e.com/x\", access_tag: x, usage: \"https://e.com/u\"}",
			"  - {name: b, type: t, url: \"https://e.com/y\", access_tag: x, usage: \"https://e.com/v\"}",
			"log:", logLine("info"),
		)},
		{"日志级别非法", docs(
			head[0], head[1], "adapters:",
			adapterLine("a", "https://e.com/x", "x"),
			"log:", logLine("verbose"),
		)},
		{"映射过期格式非法", docs(
			head[0], head[1], "adapters:",
			adapterLine("a", "https://e.com/x", "x"),
			"mapping:", "  - {etag: E, access_tag: x, expired_at: \"2099/12/31\"}",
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
	m := Mapping{Etag: "E", AccessTag: "a", ExpiredAt: "2099-12-31"}
	expiry, err := m.Expiry()
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if expiry.Hour() != 23 || expiry.Minute() != 59 || expiry.Second() != 59 {
		t.Fatalf("仅日期应按当日 23:59:59 计: %v", expiry)
	}
}
