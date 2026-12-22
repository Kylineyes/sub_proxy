package config

import (
	"fmt"
	"net/url"
	"strings"
)

// Validate 校验配置并返回首个错误。
func (c *Config) Validate() error {
	if c.Port == 0 {
		return fmt.Errorf("port 必须在 1..65535 之间")
	}
	if err := c.validateAdapters(); err != nil {
		return err
	}
	if err := c.validatePlugins(); err != nil {
		return err
	}
	if err := c.validateSubscriptions(); err != nil {
		return err
	}
	if err := c.validateMapping(); err != nil {
		return err
	}
	if err := c.validateLog(); err != nil {
		return err
	}
	return nil
}

func (c *Config) validateAdapters() error {
	if len(c.Adapters) == 0 {
		return fmt.Errorf("adapters 不能为空")
	}
	names := map[string]struct{}{}
	for i := range c.Adapters {
		a := c.Adapters[i]
		if strings.TrimSpace(a.Name) == "" {
			return fmt.Errorf("adapters[%d].name 不能为空", i)
		}
		if _, ok := names[a.Name]; ok {
			return fmt.Errorf("adapters 名称重复: %s", a.Name)
		}
		names[a.Name] = struct{}{}
		if strings.TrimSpace(a.Type) == "" {
			return fmt.Errorf("adapters[%s].type 不能为空", a.Name)
		}
		if err := checkHTTPS(a.URL); err != nil {
			return fmt.Errorf("adapters[%s].url 非法: %w", a.Name, err)
		}
		if a.Usage != "" {
			if err := checkHTTPS(a.Usage); err != nil {
				return fmt.Errorf("adapters[%s].usage 非法: %w", a.Name, err)
			}
		}
	}
	return nil
}

// validateSubscriptions 校验订阅引用、适配器归属与插件引用。
func (c *Config) validateSubscriptions() error {
	if len(c.Subscriptions) == 0 {
		return fmt.Errorf("subscriptions 不能为空")
	}
	adapterNames := map[string]struct{}{}
	for _, a := range c.Adapters {
		adapterNames[a.Name] = struct{}{}
	}
	pluginNames := map[string]struct{}{}
	for _, p := range c.Plugins {
		pluginNames[p.Name] = struct{}{}
	}
	subNames := map[string]struct{}{}
	adapterOwner := map[string]string{}
	usageByTag := map[string]string{}
	for i := range c.Subscriptions {
		s := c.Subscriptions[i]
		if strings.TrimSpace(s.Name) == "" {
			return fmt.Errorf("subscriptions[%d].name 不能为空", i)
		}
		if _, ok := subNames[s.Name]; ok {
			return fmt.Errorf("subscriptions 名称重复: %s", s.Name)
		}
		subNames[s.Name] = struct{}{}
		if strings.TrimSpace(s.AccessTag) == "" {
			return fmt.Errorf("subscriptions[%s].access_tag 不能为空", s.Name)
		}
		if len(s.Adapters) == 0 {
			return fmt.Errorf("subscriptions[%s].adapters 不能为空", s.Name)
		}
		seenAdapter := map[string]struct{}{}
		for _, name := range s.Adapters {
			if _, ok := adapterNames[name]; !ok {
				return fmt.Errorf("subscriptions[%s] 引用了不存在的 adapter: %s", s.Name, name)
			}
			if _, ok := seenAdapter[name]; ok {
				return fmt.Errorf("subscriptions[%s] 的 adapters 重复: %s", s.Name, name)
			}
			seenAdapter[name] = struct{}{}
			if owner, ok := adapterOwner[name]; ok {
				return fmt.Errorf("adapter %s 同时被 %s 与 %s 引用", name, owner, s.Name)
			}
			adapterOwner[name] = s.Name
		}
		seenPlugin := map[string]struct{}{}
		for _, name := range s.Plugins {
			if _, ok := pluginNames[name]; !ok {
				return fmt.Errorf("subscriptions[%s] 引用了不存在的 plugin: %s", s.Name, name)
			}
			if _, ok := seenPlugin[name]; ok {
				return fmt.Errorf("subscriptions[%s] 的 plugins 重复: %s", s.Name, name)
			}
			seenPlugin[name] = struct{}{}
		}
		for _, name := range s.Adapters {
			for _, a := range c.Adapters {
				if a.Name != name || a.Usage == "" {
					continue
				}
				if prev, ok := usageByTag[s.AccessTag]; ok {
					return fmt.Errorf("access_tag %s 的 usage 重复配置: %s 与 %s", s.AccessTag, prev, a.Name)
				}
				usageByTag[s.AccessTag] = a.Name
			}
		}
	}
	for _, a := range c.Adapters {
		if _, ok := adapterOwner[a.Name]; !ok {
			return fmt.Errorf("adapter %s 未被任何 subscription 引用", a.Name)
		}
	}
	return nil
}

func (c *Config) validatePlugins() error {
	seen := map[string]struct{}{}
	for i := range c.Plugins {
		p := c.Plugins[i]
		if strings.TrimSpace(p.Name) == "" {
			return fmt.Errorf("plugins[%d].name 不能为空", i)
		}
		if _, ok := seen[p.Name]; ok {
			return fmt.Errorf("plugins 名称重复: %s", p.Name)
		}
		seen[p.Name] = struct{}{}
		if p.Name == "channels" {
			channelNames := map[string]struct{}{}
			for _, ch := range p.Channels {
				if strings.TrimSpace(ch.Name) == "" {
					return fmt.Errorf("plugins[channels] 的通道 name 不能为空")
				}
				if _, ok := channelNames[ch.Name]; ok {
					return fmt.Errorf("plugins[channels] 的通道 name 重复: %s", ch.Name)
				}
				channelNames[ch.Name] = struct{}{}
			}
		}
		if p.Name == "ip_translate" && strings.TrimSpace(p.File) == "" {
			return fmt.Errorf("plugins[ip_translate].file 不能为空")
		}
	}
	return nil
}

func (c *Config) validateMapping() error {
	for i := range c.Mapping {
		m := c.Mapping[i]
		if strings.TrimSpace(m.Etag) == "" || strings.TrimSpace(m.Subscription) == "" {
			return fmt.Errorf("mapping[%d] 的 etag 与 subscription 不能为空", i)
		}
		if _, err := m.Expiry(); err != nil {
			return err
		}
		if _, ok := c.SubscriptionByName(m.Subscription); !ok {
			return fmt.Errorf("mapping[%s] 引用了不存在的 subscription: %s", m.Etag, m.Subscription)
		}
	}
	return nil
}

func (c *Config) validateLog() error {
	if len(c.Log) == 0 {
		return fmt.Errorf("log 不能为空")
	}
	levels := map[string]struct{}{"off": {}, "error": {}, "warn": {}, "info": {}, "debug": {}, "trace": {}}
	names := map[string]struct{}{}
	for i := range c.Log {
		l := c.Log[i]
		if strings.TrimSpace(l.Name) == "" {
			return fmt.Errorf("log[%d].name 不能为空", i)
		}
		if _, ok := names[l.Name]; ok {
			return fmt.Errorf("log 名称重复: %s", l.Name)
		}
		names[l.Name] = struct{}{}
		if strings.TrimSpace(l.Path) == "" {
			return fmt.Errorf("log[%s].path 不能为空", l.Name)
		}
		if _, ok := levels[l.Level]; !ok {
			return fmt.Errorf("log[%s].level 非法: %s", l.Name, l.Level)
		}
		if l.FileCount < 1 {
			return fmt.Errorf("log[%s].file_count 必须大于 0", l.Name)
		}
		if l.FileSize < 1 {
			return fmt.Errorf("log[%s].file_size 必须大于 0", l.Name)
		}
	}
	return nil
}

func checkHTTPS(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return err
	}
	if parsed.Scheme != "https" {
		return fmt.Errorf("必须使用 https")
	}
	if parsed.Host == "" {
		return fmt.Errorf("缺少主机名")
	}
	return nil
}
