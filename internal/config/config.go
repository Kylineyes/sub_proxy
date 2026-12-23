// Package config 负责配置文件的加载、解析与校验。
package config

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config 是工程顶层配置。
type Config struct {
	Host          string         `yaml:"host"`
	Port          uint16         `yaml:"port"`
	Adapters      []Adapter      `yaml:"adapters"`
	Subscriptions []Subscription `yaml:"subscriptions"`
	Plugins       []Plugin       `yaml:"plugins"`
	Mapping       []Mapping      `yaml:"mapping"`
	GeoIP         GeoIP          `yaml:"geoip"`
	Log           []Log          `yaml:"log"`
}

// Adapter 描述一个网点实例。
type Adapter struct {
	Name          string    `yaml:"name"`
	Type          string    `yaml:"type"`
	URL           string    `yaml:"url"`
	SyncFrequency uint64    `yaml:"sync_frequency"`
	Usage         string    `yaml:"usage"`
	Options       yaml.Node `yaml:"options"`
}

// DecodeOptions 将 adapter 专属的 options 解码到目标结构，拒绝未知字段。
func (a Adapter) DecodeOptions(target any) error {
	if a.Options.Kind == 0 {
		return nil
	}
	data, err := yaml.Marshal(&a.Options)
	if err != nil {
		return fmt.Errorf("序列化 options 失败: %w", err)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	return decoder.Decode(target)
}

// Subscription 描述一个对外订阅：聚合若干 adapter，并指定响应阶段的插件链。
type Subscription struct {
	Name      string   `yaml:"name"`
	AccessTag string   `yaml:"access_tag"`
	Adapters  []string `yaml:"adapters"`
	Plugins   []string `yaml:"plugins"`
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

// Mapping 描述 etag 到 subscription 的映射。
type Mapping struct {
	Etag         string `yaml:"etag"`
	Subscription string `yaml:"subscription"`
	ExpiredAt    string `yaml:"expired_at"`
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
