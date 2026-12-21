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
