package encode_test

import (
	"testing"

	"gopkg.in/yaml.v3"

	"jmsproxy/internal/encode"
	"jmsproxy/internal/model"
)

func TestClashPolicyRenameAndRules(t *testing.T) {
	nodes := []*model.Node{{
		Name: "s1|美国·洛杉矶|费率1x|GT线路", Protocol: "ss", Server: "203.0.113.10", Port: 443,
		Credentials: model.Credentials{
			Cipher: model.StringPtr("aes-256-gcm"), Password: model.StringPtr("pass"),
		},
	}}
	policy := &model.ClashPolicy{
		Groups: []model.ProxyGroup{
			{Name: "PROXY", Type: "select", Proxies: []string{"old-node", "DIRECT"}},
			{Name: "AUTO", Type: "url-test", Proxies: []string{"old-node"},
				URL: "https://example.com", Interval: intPtr(300), Tolerance: intPtr(50)},
		},
		Rules: []string{"DOMAIN-SUFFIX,example.com,PROXY", "MATCH,PROXY"},
	}
	out, err := encode.Clash(nodes, policy, map[string]string{"old-node": nodes[0].Name})
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	var doc struct {
		Groups []struct {
			Name    string   `yaml:"name"`
			Proxies []string `yaml:"proxies"`
			URL     string   `yaml:"url"`
		} `yaml:"proxy-groups"`
		Rules []string `yaml:"rules"`
	}
	if err := yaml.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("YAML 解码失败: %v", err)
	}
	if len(doc.Groups) != 2 || doc.Groups[0].Proxies[0] != nodes[0].Name {
		t.Fatalf("组内旧名未替换: %+v", doc.Groups)
	}
	if doc.Groups[1].URL != "https://example.com" {
		t.Fatalf("组额外字段丢失: %+v", doc.Groups[1])
	}
	if len(doc.Rules) != 2 || doc.Rules[0] != "DOMAIN-SUFFIX,example.com,PROXY" {
		t.Fatalf("规则未保留: %v", doc.Rules)
	}
}

func intPtr(v int) *int { return &v }
