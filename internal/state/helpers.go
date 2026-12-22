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

// cloneUsage 复制用量记录。
func cloneUsage(in *model.Usage) *model.Usage {
	if in == nil {
		return nil
	}
	out := *in
	return &out
}
