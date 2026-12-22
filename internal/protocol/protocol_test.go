package protocol

import (
	"encoding/base64"
	"strings"
	"testing"

	"jmsproxy/internal/model"
)

type stubCodec struct{ name Protocol }

func (s stubCodec) Protocol() Protocol { return s.name }

func (s stubCodec) Parse(string) (*model.Node, error) { return &model.Node{}, nil }

func (s stubCodec) Build(*model.Node) (string, error) { return "", nil }

func TestNormalize(t *testing.T) {
	cases := map[string]Protocol{
		"ss":           SS,
		"SS":           SS,
		" shadowsocks": SS,
		"vless":        VLESS,
		"VLESS":        VLESS,
	}
	for raw, want := range cases {
		got, ok := Normalize(raw)
		if !ok || got != want {
			t.Fatalf("Normalize(%q) = %q,%v，期望 %q", raw, got, ok, want)
		}
	}
	if _, ok := Normalize("vmess"); ok {
		t.Fatal("未知协议不应归一化成功")
	}
}

func TestRegisterDuplicate(t *testing.T) {
	if err := Register(stubCodec{name: "test-proto"}); err != nil {
		t.Fatalf("首次注册应成功: %v", err)
	}
	if err := Register(stubCodec{name: "test-proto"}); err == nil {
		t.Fatal("重复注册应返回错误")
	}
	if err := Register(nil); err == nil {
		t.Fatal("空实现应返回错误")
	}
}

func TestSupported(t *testing.T) {
	got := Supported()
	seen := map[Protocol]bool{}
	for _, name := range got {
		seen[name] = true
	}
	if !seen[SS] || !seen[VLESS] {
		t.Fatalf("应包含 ss 与 vless: %v", got)
	}
}

func TestSSRoundTrip(t *testing.T) {
	plain := "aes-256-gcm:pass@192.0.2.1:8388"
	line := "ss://" + base64.RawStdEncoding.EncodeToString([]byte(plain)) + "#node"
	node, err := ParseLink(line)
	if err != nil {
		t.Fatalf("解析 ss 失败: %v", err)
	}
	if node.Protocol != SS || node.Server != "192.0.2.1" || node.Port != 8388 {
		t.Fatalf("ss 字段异常: %+v", node)
	}
	built, err := BuildLink(node)
	if err != nil {
		t.Fatalf("生成 ss 失败: %v", err)
	}
	if !strings.HasPrefix(built, "ss://") || !strings.HasSuffix(built, "#node") {
		t.Fatalf("ss 链接异常: %s", built)
	}
}

func TestVLESSRoundTrip(t *testing.T) {
	line := "vless://uuid-1@192.0.2.2:443?encryption=none&security=reality&sni=example.com" +
		"&fp=chrome&pbk=pub&sid=abcd&type=tcp#node"
	node, err := ParseLink(line)
	if err != nil {
		t.Fatalf("解析 vless 失败: %v", err)
	}
	if node.Protocol != VLESS || node.Server != "192.0.2.2" || node.Port != 443 {
		t.Fatalf("vless 字段异常: %+v", node)
	}
	built, err := BuildLink(node)
	if err != nil {
		t.Fatalf("生成 vless 失败: %v", err)
	}
	for _, want := range []string{"vless://uuid-1@192.0.2.2:443", "security=reality", "sni=example.com"} {
		if !strings.Contains(built, want) {
			t.Fatalf("vless 链接缺少 %q: %s", want, built)
		}
	}
}

func TestUnknownProtocol(t *testing.T) {
	if _, err := ParseLink("vmess://abc"); err == nil {
		t.Fatal("未知协议解析应报错")
	}
	if _, err := BuildLink(&model.Node{Protocol: "vmess"}); err == nil {
		t.Fatal("未知协议生成应报错")
	}
}
