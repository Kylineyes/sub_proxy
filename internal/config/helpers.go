package config

import "sort"

// SubscriptionByName 按名称查找订阅。
func (c *Config) SubscriptionByName(name string) (Subscription, bool) {
	for _, s := range c.Subscriptions {
		if s.Name == name {
			return s, true
		}
	}
	return Subscription{}, false
}

// AdapterAccessTag 返回 adapter 名称到 access_tag 的映射。
func (c *Config) AdapterAccessTag() map[string]string {
	out := map[string]string{}
	for _, s := range c.Subscriptions {
		for _, name := range s.Adapters {
			out[name] = s.AccessTag
		}
	}
	return out
}

// AccessTagAdapters 返回按 access_tag 聚合的 adapter 名称顺序，保持 subscriptions 配置顺序。
func (c *Config) AccessTagAdapters() map[string][]string {
	out := map[string][]string{}
	for _, s := range c.Subscriptions {
		out[s.AccessTag] = append(out[s.AccessTag], s.Adapters...)
	}
	return out
}

// ChannelNames 返回通道名排序后的列表，便于稳定输出。
func (p Plugin) ChannelNames() []string {
	out := make([]string, 0, len(p.Channels))
	for _, ch := range p.Channels {
		out = append(out, ch.Name)
	}
	sort.Strings(out)
	return out
}
