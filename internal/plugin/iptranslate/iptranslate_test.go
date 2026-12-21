package iptranslate_test

import (
	"bytes"
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"jmsproxy/internal/config"
	"jmsproxy/internal/model"
	"jmsproxy/internal/plugin"
	"jmsproxy/internal/plugin/iptranslate"
)

// newPlugin 用 testdata 下的翻译表构造插件，供各用例复用。
func newPlugin(t *testing.T, file string) plugin.Plugin {
	t.Helper()
	p, err := iptranslate.New(config.Plugin{Name: "ip_translate", File: filepath.Join("testdata", file)})
	if err != nil {
		t.Fatalf("构造插件失败: %v", err)
	}
	return p
}

// apply 调用插件处理节点，出错即终止用例。
func apply(t *testing.T, p plugin.Plugin, nodes []*model.Node) []*model.Node {
	t.Helper()
	out, err := p.Apply(context.Background(), plugin.Context{}, nodes)
	if err != nil {
		t.Fatalf("Apply 返回错误: %v", err)
	}
	return out
}

// TestNewMissingFile 校验翻译表缺失时返回错误。
func TestNewMissingFile(t *testing.T) {
	_, err := iptranslate.New(config.Plugin{Name: "ip_translate", File: filepath.Join("testdata", "missing.json")})
	if err == nil {
		t.Fatal("文件缺失时应返回错误")
	}
}

// TestNewBadJSON 校验翻译表解析失败时返回错误。
func TestNewBadJSON(t *testing.T) {
	_, err := iptranslate.New(config.Plugin{Name: "ip_translate", File: filepath.Join("testdata", "bad.json")})
	if err == nil {
		t.Fatal("JSON 非法时应返回错误")
	}
}

// TestName 校验插件名不变。
func TestName(t *testing.T) {
	p := newPlugin(t, "translate.json")
	if p.Name() != "ip_translate" {
		t.Fatalf("插件名 = %q", p.Name())
	}
}

// TestApplyHit 校验国家与城市均命中时替换为中文。
func TestApplyHit(t *testing.T) {
	p := newPlugin(t, "translate.json")
	node := &model.Node{Geo: &model.GeoInfo{Country: "United States", City: "Los Angeles"}}
	out := apply(t, p, []*model.Node{node})
	if out[0].Geo.Country != "美国" || out[0].Geo.City != "洛杉矶" {
		t.Fatalf("翻译结果 = %q/%q", out[0].Geo.Country, out[0].Geo.City)
	}
}

// TestApplyMiss 校验未命中的值原样保留。
func TestApplyMiss(t *testing.T) {
	p := newPlugin(t, "translate.json")
	node := &model.Node{Geo: &model.GeoInfo{Country: "Atlantis", City: "Unknown City"}}
	out := apply(t, p, []*model.Node{node})
	if out[0].Geo.Country != "Atlantis" || out[0].Geo.City != "Unknown City" {
		t.Fatalf("未命中应保留原值，实际 = %q/%q", out[0].Geo.Country, out[0].Geo.City)
	}
}

// TestApplyPartialHit 校验只命中一项时另一项保持原值。
func TestApplyPartialHit(t *testing.T) {
	p := newPlugin(t, "translate.json")
	node := &model.Node{Geo: &model.GeoInfo{Country: "Japan", City: "Osaka"}}
	out := apply(t, p, []*model.Node{node})
	if out[0].Geo.Country != "日本" || out[0].Geo.City != "Osaka" {
		t.Fatalf("部分命中结果 = %q/%q", out[0].Geo.Country, out[0].Geo.City)
	}
}

// TestApplySkipNoGeo 校验 Geo 为空的节点被跳过且原切片原样返回。
func TestApplySkipNoGeo(t *testing.T) {
	p := newPlugin(t, "translate.json")
	node := &model.Node{Name: "n1"}
	out := apply(t, p, []*model.Node{nil, node})
	if len(out) != 2 || out[1] != node {
		t.Fatal("应原样返回原切片")
	}
}

// TestApplyMissLogsWarn 校验未命中时通过默认 logger 写出 target=translate 的 warn 日志。
func TestApplyMissLogsWarn(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	p := newPlugin(t, "translate.json")
	node := &model.Node{Geo: &model.GeoInfo{Country: "Atlantis", City: "Los Angeles"}}
	apply(t, p, []*model.Node{node})

	log := buf.String()
	if !strings.Contains(log, "target=translate") || !strings.Contains(log, "Atlantis") {
		t.Fatalf("warn 日志不符合预期: %q", log)
	}
}
