package channels_test

import (
	"context"
	"testing"

	"jmsproxy/internal/config"
	"jmsproxy/internal/model"
	"jmsproxy/internal/plugin"
	"jmsproxy/internal/plugin/channels"
)

func strPtr(v string) *string { return &v }

func newPlugin(t *testing.T, list []config.Channel) plugin.Plugin {
	t.Helper()
	p, err := channels.New(config.Plugin{Name: "channels", Channels: list})
	if err != nil {
		t.Fatalf("构造插件失败: %v", err)
	}
	return p
}

// applyOne 对单个节点执行插件并返回改名后的名称。
func applyOne(t *testing.T, p plugin.Plugin, node *model.Node, geo model.GeoTable) string {
	t.Helper()
	session := plugin.NewSession(geo)
	out, err := p.Apply(context.Background(), plugin.Context{Session: session}, []*model.Node{node})
	if err != nil {
		t.Fatalf("Apply 返回错误: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("输出节点数 = %d", len(out))
	}
	return out[0].Name
}

func defaultChannels() []config.Channel {
	return []config.Channel{
		{Name: "s1", Rate: strPtr("1x"), Note: strPtr("GT线路")},
		{Name: "s2", Note: strPtr("只有备注")},
		{Name: "s3", Rate: strPtr("0.1x")},
		{Name: "s4"},
	}
}

func TestDisplayNameCases(t *testing.T) {
	us := model.GeoTable{"1.2.3.4": {Country: "美国", City: "洛杉矶"}}
	domainGeo := model.GeoTable{"c50s2.example.com": {Country: "美国", City: "洛杉矶"}}
	countryOnly := model.GeoTable{"45.78.4.224": {Country: "美国"}}
	empty := []config.Channel{}
	cases := []struct {
		name  string
		node  *model.Node
		geo   model.GeoTable
		chans []config.Channel
		want  string
	}{
		{"命中通道完整标注", &model.Node{Name: "JMS-1@c50s1.example.com:443", Server: "1.2.3.4"}, us,
			nil, "s1|美国·洛杉矶|费率1x|GT线路"},
		{"未命中通道仅服务名与所在地", &model.Node{Name: "JMS-1@c50s9.example.com:443", Server: "1.2.3.4"}, us,
			nil, "s9|美国·洛杉矶"},
		{"域名无位置", &model.Node{Name: "JMS-1@c50s1.example.com:443", Server: "c50s1.example.com"}, nil,
			empty, "s1|域名，地址未知"},
		{"IP 无位置省略所在地", &model.Node{Name: "JMS-1@c50s1.example.com:443", Server: "45.78.4.224"}, nil,
			empty, "s1"},
		{"仅备注", &model.Node{Name: "JMS-1@c50s2.example.com:443", Server: "1.2.3.4"}, us,
			nil, "s2|美国·洛杉矶|只有备注"},
		{"仅系数", &model.Node{Name: "JMS-1@c50s3.example.com:443", Server: "1.2.3.4"}, us,
			nil, "s3|美国·洛杉矶|费率0.1x"},
		{"命中但系数备注皆缺省", &model.Node{Name: "JMS-1@c50s4.example.com:443", Server: "1.2.3.4"}, us,
			nil, "s4|美国·洛杉矶"},
		{"IP 无位置但有通道标注", &model.Node{Name: "JMS-1@c50s1.example.com:443", Server: "45.78.4.224"}, nil,
			nil, "s1|费率1x|GT线路"},
		{"无 @ 时用 Server 取名", &model.Node{Name: "JMS-1", Server: "c50s2.example.com"}, domainGeo,
			nil, "s2|美国·洛杉矶|只有备注"},
		{"服务名提取不到保留原名", &model.Node{Name: "no-at-sign"}, nil, empty, "no-at-sign"},
		{"主机无 s 数字段", &model.Node{Name: "JMS-1@edge.example.com:443", Server: "1.2.3.4"}, us,
			nil, "edge|美国·洛杉矶"},
		{"多个 @ 取最后一个", &model.Node{Name: "a@b@c50s1.example.com:443", Server: "1.2.3.4"}, us,
			nil, "s1|美国·洛杉矶|费率1x|GT线路"},
		{"仅有国家且地址为 IP", &model.Node{Name: "JMS-1@c50s1.example.com:443", Server: "45.78.4.224"}, countryOnly,
			empty, "s1"},
		{"域名按服务标识复用地理信息", &model.Node{Name: "JMS-1@c50s1.example.com:443", Server: "c50s1.example.com"},
			model.GeoTable{"c50s1": {Country: "美国", City: "洛杉矶"}}, nil, "s1|美国·洛杉矶|费率1x|GT线路"},
		{"IPv6 地址按 IP 处理", &model.Node{Name: "JMS-1@c50s1.example.com:443", Server: "[2001:db8::1]"}, nil,
			empty, "s1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			list := tc.chans
			if list == nil {
				list = defaultChannels()
			}
			got := applyOne(t, newPlugin(t, list), tc.node, tc.geo)
			if got != tc.want {
				t.Fatalf("展示名 = %q，期望 %q", got, tc.want)
			}
		})
	}
}

func TestNameAndSlice(t *testing.T) {
	p := newPlugin(t, defaultChannels())
	if p.Name() != "channels" {
		t.Fatalf("插件名 = %q", p.Name())
	}
	nodes := []*model.Node{nil, {Name: "JMS-1@c50s1.example.com:443", Server: "1.2.3.4"}}
	out, err := p.Apply(context.Background(), plugin.Context{Session: plugin.NewSession(nil)}, nodes)
	if err != nil {
		t.Fatalf("Apply 返回错误: %v", err)
	}
	if len(out) != 2 || out[1] != nodes[1] {
		t.Fatal("应原样返回入参切片")
	}
}
