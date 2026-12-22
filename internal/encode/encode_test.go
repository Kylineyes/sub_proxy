package encode_test

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"jmsproxy/internal/adapter/justmysocks"
	"jmsproxy/internal/encode"
	"jmsproxy/internal/model"
)

// readSample 读取 testdata 下的样本文件。
func readSample(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("读取样本失败: %v", err)
	}
	return string(data)
}

// TestV2RayByteRoundTrip 校验解码后解析再编码可逐字节复原原始正文。
func TestV2RayByteRoundTrip(t *testing.T) {
	raw := strings.TrimSpace(readSample(t, "v2ray_sample.txt"))
	sub, err := justmysocks.Parse(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	out, err := encode.V2Ray(sub.Nodes)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	if out != raw {
		t.Fatalf("v2ray 编码未逐字节复原:\n期望 %s\n实际 %s", raw, out)
	}
}

// TestClashRoundTrip 校验 clash 编码后再次解析字段一致。
func TestClashRoundTrip(t *testing.T) {
	first, err := justmysocks.Parse(readSample(t, "clash_sample.yaml"))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	out, err := encode.Clash(first.Nodes, first.Clash, nil)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	second, err := justmysocks.ParseClash(out)
	if err != nil {
		t.Fatalf("再解析失败: %v", err)
	}
	if len(second.Nodes) != 2 {
		t.Fatalf("往返节点数不符: %d", len(second.Nodes))
	}
	if second.Nodes[0].Raw["custom-tag"] != "keep-me" {
		t.Fatalf("Raw 自定义字段未透传: %v", second.Nodes[0].Raw)
	}
}

// TestSSLinkNoPadding 校验 ss 链接的 base64 部分不含 '=' 填充。
func TestSSLinkNoPadding(t *testing.T) {
	nodes := []*model.Node{{
		Name:     "NODE-ss-01@example.com:33518",
		Protocol: "ss",
		Server:   "203.0.113.10",
		Port:     33518,
		Credentials: model.Credentials{
			Cipher:   model.StringPtr("aes-256-gcm"),
			Password: model.StringPtr("EXAMPLEpass123"),
		},
	}}
	out, err := encode.V2Ray(nodes)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	plain, err := base64.StdEncoding.DecodeString(out)
	if err != nil {
		t.Fatalf("整体 base64 解码失败: %v", err)
	}
	line := string(plain)
	body := strings.TrimPrefix(strings.SplitN(line, "#", 2)[0], "ss://")
	if strings.Contains(body, "=") {
		t.Fatalf("ss base64 不应含填充: %q", body)
	}
	if !strings.HasPrefix(line, "ss://") || !strings.HasSuffix(line, "#NODE-ss-01@example.com:33518") {
		t.Fatalf("ss 链接结构不符: %q", line)
	}
}

// TestVLESSQueryOrder 校验 vless 固定参数序与 Raw 其余参数按字典序追加。
func TestVLESSQueryOrder(t *testing.T) {
	nodes := []*model.Node{{
		Name:     "n",
		Protocol: "vless",
		Server:   "203.0.113.11",
		Port:     443,
		Credentials: model.Credentials{
			UUID: model.StringPtr("11111111-2222-3333-4444-555555555555"),
		},
		Flow:      model.StringPtr("xtls-rprx-vision"),
		Transport: &model.Transport{Type: model.StringPtr("tcp")},
		TLS: &model.TLSConfig{
			Enabled:     model.BoolPtr(true),
			SNI:         model.StringPtr("portal.example.com"),
			Fingerprint: model.StringPtr("chrome"),
			Reality: &model.Reality{
				PublicKey: model.StringPtr("PK"),
				ShortID:   model.StringPtr("SID"),
			},
		},
		Raw: map[string]any{"zzz": "1", "aaa": "2"},
	}}
	out, err := encode.V2Ray(nodes)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	plain, _ := base64.StdEncoding.DecodeString(out)
	query := strings.SplitN(strings.SplitN(string(plain), "?", 2)[1], "#", 2)[0]
	want := "encryption=none&flow=xtls-rprx-vision&security=reality&sni=portal.example.com" +
		"&fp=chrome&pbk=PK&sid=SID&type=tcp&aaa=2&zzz=1"
	if query != want {
		t.Fatalf("vless 参数序不符:\n期望 %s\n实际 %s", want, query)
	}
}

// TestClashStructure 校验 clash 输出的 proxies、PROXY 组与 MATCH 规则。
func TestClashStructure(t *testing.T) {
	nodes := []*model.Node{{
		Name:     "n1",
		Protocol: "ss",
		Server:   "203.0.113.10",
		Port:     33518,
		Credentials: model.Credentials{
			Cipher:   model.StringPtr("aes-256-gcm"),
			Password: model.StringPtr("EXAMPLEpass123"),
		},
	}}
	out, err := encode.Clash(nodes, nil, nil)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	var doc struct {
		Proxies []map[string]any `yaml:"proxies"`
		Groups  []struct {
			Name    string   `yaml:"name"`
			Type    string   `yaml:"type"`
			Proxies []string `yaml:"proxies"`
		} `yaml:"proxy-groups"`
		Rules []string `yaml:"rules"`
	}
	if err := yaml.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("YAML 解码失败: %v", err)
	}
	if len(doc.Proxies) != 1 || doc.Proxies[0]["name"] != "n1" {
		t.Fatalf("proxies 不符: %v", doc.Proxies)
	}
	if len(doc.Groups) != 1 || doc.Groups[0].Name != "PROXY" || doc.Groups[0].Type != "select" {
		t.Fatalf("proxy-groups 不符: %v", doc.Groups)
	}
	if len(doc.Groups[0].Proxies) != 2 || doc.Groups[0].Proxies[1] != "DIRECT" {
		t.Fatalf("PROXY 组成员不符: %v", doc.Groups[0].Proxies)
	}
	if len(doc.Rules) != 1 || doc.Rules[0] != "MATCH,PROXY" {
		t.Fatalf("rules 不符: %v", doc.Rules)
	}
}
