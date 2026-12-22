package state

import "jmsproxy/internal/model"

// cloneNodes 深拷贝节点列表，避免调用方与状态互相影响。
func cloneNodes(in []*model.Node) []*model.Node {
	if in == nil {
		return nil
	}
	return model.CloneNodes(in)
}

// cloneGeo 复制地理信息表。
func cloneGeo(in model.GeoTable) model.GeoTable {
	if in == nil {
		return nil
	}
	out := make(model.GeoTable, len(in))
	for server, info := range in {
		out[server] = info
	}
	return out
}

// clonePolicy 深拷贝 clash 策略。
func clonePolicy(in *model.ClashPolicy) *model.ClashPolicy {
	if in == nil {
		return nil
	}
	out := &model.ClashPolicy{
		Groups: make([]model.ProxyGroup, 0, len(in.Groups)),
		Rules:  append([]string(nil), in.Rules...),
	}
	for _, group := range in.Groups {
		copyGroup := group
		copyGroup.Proxies = append([]string(nil), group.Proxies...)
		if group.Extra != nil {
			copyGroup.Extra = make(map[string]any, len(group.Extra))
			for key, value := range group.Extra {
				copyGroup.Extra[key] = value
			}
		}
		out.Groups = append(out.Groups, copyGroup)
	}
	return out
}

// cloneUsage 复制用量记录。
func cloneUsage(in *model.Usage) *model.Usage {
	if in == nil {
		return nil
	}
	out := *in
	return &out
}
