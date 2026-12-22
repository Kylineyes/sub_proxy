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

func newPlugin(t *testing.T, file string) plugin.Plugin {
	t.Helper()
	p, err := iptranslate.New(config.Plugin{Name: "ip_translate", File: filepath.Join("testdata", file)})
	if err != nil {
		t.Fatalf("构造插件失败: %v", err)
	}
	return p
}

// apply 使用请求级 Session 执行插件，返回本次会话。
func apply(t *testing.T, p plugin.Plugin, nodes []*model.Node, geo model.GeoTable) *plugin.Session {
	t.Helper()
	session := plugin.NewSession(geo)
	if _, err := p.Apply(context.Background(), plugin.Context{Session: session}, nodes); err != nil {
		t.Fatalf("Apply 返回错误: %v", err)
	}
	return session
}

func TestNewMissingFile(t *testing.T) {
	_, err := iptranslate.New(config.Plugin{Name: "ip_translate", File: filepath.Join("testdata", "missing.json")})
	if err == nil {
		t.Fatal("文件缺失时应返回错误")
	}
}

func TestNewBadJSON(t *testing.T) {
	_, err := iptranslate.New(config.Plugin{Name: "ip_translate", File: filepath.Join("testdata", "bad.json")})
	if err == nil {
		t.Fatal("JSON 非法时应返回错误")
	}
}

func TestName(t *testing.T) {
	p := newPlugin(t, "translate.json")
	if p.Name() != "ip_translate" {
		t.Fatalf("插件名 = %q", p.Name())
	}
}

func TestApplyHit(t *testing.T) {
	p := newPlugin(t, "translate.json")
	node := &model.Node{Name: "n1", Server: "1.1.1.1"}
	geo := model.GeoTable{"1.1.1.1": {Country: "United States", City: "Los Angeles"}}
	session := apply(t, p, []*model.Node{node}, geo)
	info, ok := session.Geo("1.1.1.1")
	if !ok || info.Country != "美国" || info.City != "洛杉矶" {
		t.Fatalf("翻译结果 = %+v", info)
	}
}

func TestApplyMiss(t *testing.T) {
	p := newPlugin(t, "translate.json")
	node := &model.Node{Name: "n1", Server: "1.1.1.1"}
	geo := model.GeoTable{"1.1.1.1": {Country: "Atlantis", City: "Unknown City"}}
	session := apply(t, p, []*model.Node{node}, geo)
	info, _ := session.Geo("1.1.1.1")
	if info.Country != "Atlantis" || info.City != "Unknown City" {
		t.Fatalf("未命中应保留原值，实际 = %+v", info)
	}
}

func TestApplyPartialHit(t *testing.T) {
	p := newPlugin(t, "translate.json")
	node := &model.Node{Name: "n1", Server: "1.1.1.1"}
	geo := model.GeoTable{"1.1.1.1": {Country: "Japan", City: "Osaka"}}
	session := apply(t, p, []*model.Node{node}, geo)
	info, _ := session.Geo("1.1.1.1")
	if info.Country != "日本" || info.City != "Osaka" {
		t.Fatalf("部分命中结果 = %+v", info)
	}
}

func TestApplySkipNoGeo(t *testing.T) {
	p := newPlugin(t, "translate.json")
	node := &model.Node{Name: "n1"}
	out, err := p.Apply(context.Background(), plugin.Context{Session: plugin.NewSession(nil)},
		[]*model.Node{nil, node})
	if err != nil {
		t.Fatalf("Apply 返回错误: %v", err)
	}
	if len(out) != 2 || out[1] != node {
		t.Fatal("应原样返回原切片")
	}
}

func TestApplyMissLogsWarn(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	p := newPlugin(t, "translate.json")
	node := &model.Node{Name: "n1", Server: "1.1.1.1"}
	geo := model.GeoTable{"1.1.1.1": {Country: "Atlantis", City: "Los Angeles"}}
	apply(t, p, []*model.Node{node}, geo)

	log := buf.String()
	if !strings.Contains(log, "target=translate") || !strings.Contains(log, "Atlantis") {
		t.Fatalf("warn 日志不符合预期: %q", log)
	}
}
