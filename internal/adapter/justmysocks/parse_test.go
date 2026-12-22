package justmysocks_test

import (
	"os"
	"testing"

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

// TestParseDetectV2Ray 验证 base64 正文被识别为 v2ray 并正确解析。
func TestParseDetectV2Ray(t *testing.T) {
	sub, err := justmysocks.Parse(readSample(t, "v2ray_sample.txt"))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if sub.Format != model.FormatV2Ray {
		t.Fatalf("格式应为 v2ray，实际 %s", sub.Format)
	}
	if len(sub.Nodes) != 2 {
		t.Fatalf("节点数应为 2，实际 %d", len(sub.Nodes))
	}
}

// TestParseV2RayFields 校验 ss 与 vless 关键字段映射。
func TestParseV2RayFields(t *testing.T) {
	sub, err := justmysocks.Parse(readSample(t, "v2ray_sample.txt"))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	ss := sub.Nodes[0]
	if ss.Protocol != "ss" || ss.Server != "203.0.113.10" || ss.Port != 33518 {
		t.Fatalf("ss 基础字段不符: %+v", ss)
	}
	if ss.Credentials.Cipher == nil || *ss.Credentials.Cipher != "aes-256-gcm" {
		t.Fatalf("ss cipher 不符")
	}
	if ss.Name != "NODE-ss-01@example.com:33518" {
		t.Fatalf("ss 名称未正确百分号解码: %q", ss.Name)
	}
	vl := sub.Nodes[1]
	if vl.Protocol != "vless" || vl.Server != "203.0.113.11" || vl.Port != 443 {
		t.Fatalf("vless 基础字段不符: %+v", vl)
	}
	if vl.Credentials.UUID == nil || *vl.Credentials.UUID != "11111111-2222-3333-4444-555555555555" {
		t.Fatalf("vless uuid 不符")
	}
	if vl.Flow == nil || *vl.Flow != "xtls-rprx-vision" {
		t.Fatalf("vless flow 不符")
	}
	if vl.Transport == nil || vl.Transport.Type == nil || *vl.Transport.Type != "tcp" {
		t.Fatalf("vless transport 不符")
	}
	if vl.TLS == nil || vl.TLS.Enabled == nil || !*vl.TLS.Enabled || vl.TLS.Reality == nil {
		t.Fatalf("vless TLS/Reality 不符: %+v", vl.TLS)
	}
	if vl.TLS.SNI == nil || *vl.TLS.SNI != "portal.example.com" {
		t.Fatalf("vless sni 不符")
	}
	if vl.Raw["encryption"] != "none" {
		t.Fatalf("vless Raw encryption 不符: %v", vl.Raw)
	}
}

// TestParseV2RayBadLine 验证坏行与未知协议被跳过而不中断整批解析。
func TestParseV2RayBadLine(t *testing.T) {
	sub, err := justmysocks.Parse(readSample(t, "v2ray_badline.txt"))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(sub.Nodes) != 2 {
		t.Fatalf("坏行样本应保留 2 个有效节点，实际 %d", len(sub.Nodes))
	}
}

// TestParseClash 校验 clash 解析、REALITY 映射与 Raw 透传。
func TestParseClash(t *testing.T) {
	sub, err := justmysocks.Parse(readSample(t, "clash_sample.yaml"))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if sub.Format != model.FormatClash || len(sub.Nodes) != 2 {
		t.Fatalf("clash 解析结果不符: format=%s nodes=%d", sub.Format, len(sub.Nodes))
	}
	ss := sub.Nodes[0]
	if ss.Protocol != "ss" || ss.Server != "203.0.113.10" || ss.Port != 33518 {
		t.Fatalf("clash ss 字段不符: %+v", ss)
	}
	if ss.UDP == nil || !*ss.UDP {
		t.Fatalf("clash ss udp 应为 true")
	}
	if ss.Raw["custom-tag"] != "keep-me" {
		t.Fatalf("clash Raw 未保留自定义字段: %v", ss.Raw)
	}
	vl := sub.Nodes[1]
	if vl.Credentials.UUID == nil || *vl.Credentials.UUID != "11111111-2222-3333-4444-555555555555" {
		t.Fatalf("clash vless uuid 不符")
	}
	if vl.TLS == nil || vl.TLS.Reality == nil || vl.TLS.Reality.PublicKey == nil {
		t.Fatalf("clash vless reality 不符: %+v", vl.TLS)
	}
	if *vl.TLS.Reality.ShortID != "0123456789abcdef" {
		t.Fatalf("clash vless short-id 不符")
	}
	if sub.Clash == nil || len(sub.Clash.Groups) != 2 || len(sub.Clash.Rules) != 2 {
		t.Fatalf("clash 策略未解析: %+v", sub.Clash)
	}
	if sub.Clash.Groups[1].Type != "url-test" || sub.Clash.Groups[1].Interval == nil {
		t.Fatalf("代理组字段不符: %+v", sub.Clash.Groups[1])
	}
}

// TestParseUnknown 验证无法识别的正文返回错误。
func TestParseUnknown(t *testing.T) {
	if _, err := justmysocks.Parse("这不是订阅内容"); err == nil {
		t.Fatalf("无法识别的正文应当返回错误")
	}
}

// TestRoundTripV2Ray 验证 v2ray 解析与编码往返一致。
func TestRoundTripV2Ray(t *testing.T) {
	raw := readSample(t, "v2ray_sample.txt")
	first, err := justmysocks.Parse(raw)
	if err != nil {
		t.Fatalf("首次解析失败: %v", err)
	}
	encoded, err := encode.V2Ray(first.Nodes)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	second, err := justmysocks.Parse(encoded)
	if err != nil {
		t.Fatalf("再解析失败: %v", err)
	}
	if len(second.Nodes) != len(first.Nodes) {
		t.Fatalf("往返节点数不一致: %d != %d", len(second.Nodes), len(first.Nodes))
	}
	for i := range first.Nodes {
		a, b := first.Nodes[i], second.Nodes[i]
		if a.Name != b.Name || a.Server != b.Server || a.Port != b.Port || a.Protocol != b.Protocol {
			t.Fatalf("第 %d 个节点往返不一致: %+v != %+v", i, a, b)
		}
	}
}

// TestRoundTripClash 验证 clash 解析与编码往返并保留 Raw 自定义字段。
func TestRoundTripClash(t *testing.T) {
	first, err := justmysocks.Parse(readSample(t, "clash_sample.yaml"))
	if err != nil {
		t.Fatalf("首次解析失败: %v", err)
	}
	encoded, err := encode.Clash(first.Nodes, first.Clash, nil)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	second, err := justmysocks.ParseClash(encoded)
	if err != nil {
		t.Fatalf("再解析失败: %v", err)
	}
	if len(second.Nodes) != len(first.Nodes) {
		t.Fatalf("往返节点数不一致: %d != %d", len(second.Nodes), len(first.Nodes))
	}
	if second.Nodes[0].Raw["custom-tag"] != "keep-me" {
		t.Fatalf("往返后自定义字段丢失: %v", second.Nodes[0].Raw)
	}
	if second.Nodes[1].TLS == nil || second.Nodes[1].TLS.Reality == nil {
		t.Fatalf("往返后 REALITY 丢失")
	}
}
