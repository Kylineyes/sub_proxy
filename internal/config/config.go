// Package config 负责配置文件的加载、解析与校验。
package config

import (
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config 是工程顶层配置。
type Config struct {
	Host     string    `yaml:"host"`
	Port     uint16    `yaml:"port"`
	Adapters []Adapter `yaml:"adapters"`
	Plugins  []Plugin  `yaml:"plugins"`
	Mapping  []Mapping `yaml:"mapping"`
	GeoIP    GeoIP     `yaml:"geoip"`
	Log      []Log     `yaml:"log"`
}

// Adapter 描述一个网点实例。
type Adapter struct {
	Name          string `yaml:"name"`
	Type          string `yaml:"type"`
	URL           string `yaml:"url"`
	AccessTag     string `yaml:"access_tag"`
	SyncFrequency uint64 `yaml:"sync_frequency"`
	Usage         string `yaml:"usage"`
}

// Plugin 描述一个插件实例。
type Plugin struct {
	Name     string    `yaml:"name"`
	File     string    `yaml:"file"`
	Channels []Channel `yaml:"channels"`
}

// Channel 描述一个通道的计费系数与备注。
type Channel struct {
	Name string  `yaml:"name"`
	Rate *string `yaml:"rate"`
	Note *string `yaml:"note"`
}

// Mapping 描述 etag 到 access_tag 的映射。
type Mapping struct {
	Etag      string `yaml:"etag"`
	AccessTag string `yaml:"access_tag"`
	ExpiredAt string `yaml:"expired_at"`
}

// GeoIP 描述地理位置查询参数。
type GeoIP struct {
	Endpoint             string `yaml:"endpoint"`
	BatchSize            int    `yaml:"batch_size"`
	BatchIntervalSeconds int    `yaml:"batch_interval_seconds"`
	CacheTTLHours        int    `yaml:"cache_ttl_hours"`
}

// Log 描述一个日志实例。
type Log struct {
	Name      string `yaml:"name"`
	Path      string `yaml:"path"`
	Level     string `yaml:"level"`
	FileCount int    `yaml:"file_count"`
	FileSize  int64  `yaml:"file_size"`
}

// Load 读取并校验配置文件。
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取配置失败: %w", err)
	}
	var cfg Config
	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("解析配置失败: %w", err)
	}
	cfg.applyDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *Config) applyDefaults() {
	if c.GeoIP.Endpoint == "" {
		c.GeoIP.Endpoint = "http://ip-api.com/batch"
	}
	if c.GeoIP.BatchSize <= 0 {
		c.GeoIP.BatchSize = 100
	}
	if c.GeoIP.BatchIntervalSeconds < 0 {
		c.GeoIP.BatchIntervalSeconds = 0
	}
	if c.GeoIP.CacheTTLHours <= 0 {
		c.GeoIP.CacheTTLHours = 168
	}
}

// Expiry 解析过期时间，仅日期按当日 23:59:59 计。
func (m Mapping) Expiry() (time.Time, error) {
	value := strings.TrimSpace(m.ExpiredAt)
	if value == "" {
		return time.Time{}, fmt.Errorf("mapping[%s] 缺少 expired_at", m.Etag)
	}
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", value, time.Local); err == nil {
		return t, nil
	}
	t, err := time.ParseInLocation("2006-01-02", value, time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("mapping[%s] 的 expired_at 格式非法: %s", m.Etag, value)
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, time.Local), nil
}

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
	usageByTag := map[string]string{}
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
		if strings.TrimSpace(a.AccessTag) == "" {
			return fmt.Errorf("adapters[%s].access_tag 不能为空", a.Name)
		}
		if err := checkHTTPS(a.URL); err != nil {
			return fmt.Errorf("adapters[%s].url 非法: %w", a.Name, err)
		}
		if a.Usage != "" {
			if err := checkHTTPS(a.Usage); err != nil {
				return fmt.Errorf("adapters[%s].usage 非法: %w", a.Name, err)
			}
			if prev, ok := usageByTag[a.AccessTag]; ok {
				return fmt.Errorf("access_tag %s 的 usage 重复配置: %s 与 %s", a.AccessTag, prev, a.Name)
			}
			usageByTag[a.AccessTag] = a.Name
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
		if strings.TrimSpace(m.Etag) == "" || strings.TrimSpace(m.AccessTag) == "" {
			return fmt.Errorf("mapping[%d] 的 etag 与 access_tag 不能为空", i)
		}
		if _, err := m.Expiry(); err != nil {
			return err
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

// AccessTags 返回配置中出现的全部 access_tag，按首次出现顺序去重。
func (c *Config) AccessTags() []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(c.Adapters))
	for _, a := range c.Adapters {
		if _, ok := seen[a.AccessTag]; ok {
			continue
		}
		seen[a.AccessTag] = struct{}{}
		out = append(out, a.AccessTag)
	}
	return out
}

// SortAdaptersByTag 返回按 access_tag 分组的实例，组内保持配置顺序。
func (c *Config) SortAdaptersByTag() map[string][]Adapter {
	groups := map[string][]Adapter{}
	for _, a := range c.Adapters {
		groups[a.AccessTag] = append(groups[a.AccessTag], a)
	}
	return groups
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
