package state

import (
	"fmt"
	"net"
	"sort"
	"strings"

	"jmsproxy/internal/model"
)

// mergeClash 按同名规则合并 clash 节点：同名同址丢弃、域名与 IP 并存保留 IP、同类多址加序号。
func mergeClash(nodes []*model.Node) []*model.Node {
	groups := map[string][]*model.Node{}
	order := make([]string, 0)
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if _, ok := groups[n.Name]; !ok {
			order = append(order, n.Name)
		}
		groups[n.Name] = append(groups[n.Name], n)
	}
	keep := make(map[*model.Node]string, len(nodes))
	for _, name := range order {
		dedup := dedupByServer(groups[name])
		if hasIPServer(dedup) {
			dedup = onlyIPServer(dedup)
		}
		for i, n := range dedup {
			if i == 0 {
				keep[n] = name
			} else {
				keep[n] = fmt.Sprintf("%s#%d", name, i+1)
			}
		}
	}
	out := make([]*model.Node, 0, len(keep))
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if newName, ok := keep[n]; ok {
			n.Name = newName
			out = append(out, n)
		}
	}
	return out
}

// dedupByServer 丢弃同名的相同地址，仅保留首次出现。
func dedupByServer(list []*model.Node) []*model.Node {
	seen := map[string]struct{}{}
	out := make([]*model.Node, 0, len(list))
	for _, n := range list {
		if _, ok := seen[n.Server]; ok {
			continue
		}
		seen[n.Server] = struct{}{}
		out = append(out, n)
	}
	return out
}

// hasIPServer 判断列表中是否存在 IP 字面量地址。
func hasIPServer(list []*model.Node) bool {
	for _, n := range list {
		if net.ParseIP(n.Server) != nil {
			return true
		}
	}
	return false
}

// onlyIPServer 保留 IP 字面量地址，用于同名域名与 IP 并存时优先 IP。
func onlyIPServer(list []*model.Node) []*model.Node {
	out := make([]*model.Node, 0, len(list))
	for _, n := range list {
		if net.ParseIP(n.Server) != nil {
			out = append(out, n)
		}
	}
	return out
}

// joinFailures 按来源顺序拼接非空错误信息。
func joinFailures(failures map[string]string, ordered []string) string {
	parts := make([]string, 0, len(failures))
	added := map[string]struct{}{}
	for _, src := range ordered {
		added[src] = struct{}{}
		if msg := failures[src]; msg != "" {
			parts = append(parts, src+": "+msg)
		}
	}
	rest := make([]string, 0)
	for src, msg := range failures {
		if msg == "" {
			continue
		}
		if _, ok := added[src]; !ok {
			rest = append(rest, src)
		}
	}
	sort.Strings(rest)
	for _, src := range rest {
		parts = append(parts, src+": "+failures[src])
	}
	return strings.Join(parts, "; ")
}

// mergeClashPolicies 合并多个来源的代理组与规则。
// 组按名称取并集；非 MATCH 规则顺序去重；不同 MATCH 目标视为冲突。
func mergeClashPolicies(policies []*model.ClashPolicy) (*model.ClashPolicy, error) {
	out := &model.ClashPolicy{}
	groupIndex := map[string]int{}
	for _, policy := range policies {
		if policy == nil {
			continue
		}
		for _, group := range policy.Groups {
			if index, ok := groupIndex[group.Name]; ok {
				mergeGroup(&out.Groups[index], group)
				continue
			}
			groupIndex[group.Name] = len(out.Groups)
			copyGroup := group
			copyGroup.Proxies = append([]string(nil), group.Proxies...)
			out.Groups = append(out.Groups, copyGroup)
		}
	}
	if len(out.Groups) == 0 {
		return nil, nil
	}

	seenRule := map[string]struct{}{}
	seenTarget := map[string]struct{}{}
	matchTargets := make([]string, 0, 1)
	for _, policy := range policies {
		if policy == nil {
			continue
		}
		for _, rule := range policy.Rules {
			rule = strings.TrimSpace(rule)
			if rule == "" {
				continue
			}
			first := rule
			target := ""
			if idx := strings.Index(rule, ","); idx >= 0 {
				first = strings.TrimSpace(rule[:idx])
				target = strings.TrimSpace(rule[idx+1:])
			}
			if strings.EqualFold(first, "MATCH") {
				if _, ok := seenTarget[target]; !ok {
					seenTarget[target] = struct{}{}
					matchTargets = append(matchTargets, target)
				}
				continue
			}
			if _, ok := seenRule[rule]; ok {
				continue
			}
			seenRule[rule] = struct{}{}
			out.Rules = append(out.Rules, rule)
		}
	}
	if len(matchTargets) > 1 {
		return nil, fmt.Errorf("多来源 MATCH 规则冲突: %s", strings.Join(matchTargets, " / "))
	}
	if len(matchTargets) == 1 && matchTargets[0] != "" {
		out.Rules = append(out.Rules, "MATCH,"+matchTargets[0])
	}
	return out, nil
}

// mergeGroup 将同名组并入已有组。
func mergeGroup(dst *model.ProxyGroup, src model.ProxyGroup) {
	dst.Proxies = unionStrings(dst.Proxies, src.Proxies)
	if dst.Type == "" {
		dst.Type = src.Type
	}
	if dst.URL == "" {
		dst.URL = src.URL
	}
	if dst.Interval == nil {
		dst.Interval = src.Interval
	}
	if dst.Tolerance == nil {
		dst.Tolerance = src.Tolerance
	}
	if dst.Lazy == nil {
		dst.Lazy = src.Lazy
	}
	if dst.Extra == nil && src.Extra != nil {
		dst.Extra = map[string]any{}
	}
	for key, value := range src.Extra {
		if _, ok := dst.Extra[key]; !ok {
			dst.Extra[key] = value
		}
	}
}

// unionStrings 按首次出现顺序合并两个字符串列表并去重。
func unionStrings(left, right []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(left)+len(right))
	for _, value := range append(append([]string(nil), left...), right...) {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}
