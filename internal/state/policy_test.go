package state

import (
	"strings"
	"testing"

	"jmsproxy/internal/model"
)

func TestMergeClashPolicies(t *testing.T) {
	first := &model.ClashPolicy{
		Groups: []model.ProxyGroup{
			{Name: "PROXY", Type: "select", Proxies: []string{"old-a", "DIRECT"}},
		},
		Rules: []string{"DOMAIN-SUFFIX,example.com,PROXY", "MATCH,PROXY"},
	}
	second := &model.ClashPolicy{
		Groups: []model.ProxyGroup{
			{Name: "PROXY", Type: "select", Proxies: []string{"old-b", "DIRECT"}},
		},
		Rules: []string{"DOMAIN-SUFFIX,example.com,PROXY", "MATCH,PROXY"},
	}
	merged, err := mergeClashPolicies([]*model.ClashPolicy{first, second})
	if err != nil {
		t.Fatalf("合并失败: %v", err)
	}
	if len(merged.Groups) != 1 || len(merged.Groups[0].Proxies) != 3 {
		t.Fatalf("组代理应并集去重: %+v", merged.Groups)
	}
	if len(merged.Rules) != 2 || merged.Rules[1] != "MATCH,PROXY" {
		t.Fatalf("规则应去重且保留唯一 MATCH: %v", merged.Rules)
	}
}

func TestMergeClashPoliciesMatchConflict(t *testing.T) {
	a := &model.ClashPolicy{Groups: []model.ProxyGroup{{Name: "G", Type: "select"}},
		Rules: []string{"MATCH,A"}}
	b := &model.ClashPolicy{Groups: []model.ProxyGroup{{Name: "H", Type: "select"}},
		Rules: []string{"MATCH,B"}}
	_, err := mergeClashPolicies([]*model.ClashPolicy{a, b})
	if err == nil || !strings.Contains(err.Error(), "MATCH 规则冲突") {
		t.Fatalf("不同 MATCH 目标应报错: %v", err)
	}
}
