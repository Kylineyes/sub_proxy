package plugin

import (
	"testing"

	"jmsproxy/internal/model"
)

func TestSessionGeo(t *testing.T) {
	geo := model.GeoTable{"1.1.1.1": {Country: "Japan", City: "Tokyo"}}
	session := NewSession(geo)
	geo["1.1.1.1"] = model.GeoInfo{Country: "Changed", City: "Changed"}

	info, ok := session.Geo("1.1.1.1")
	if !ok || info.Country != "Japan" {
		t.Fatalf("Session 应复制输入表: %+v", info)
	}
	session.SetGeo("2.2.2.2", model.GeoInfo{Country: "美国", City: "洛杉矶"})
	if info, ok := session.Geo("2.2.2.2"); !ok || info.City != "洛杉矶" {
		t.Fatalf("SetGeo 写入失败: %+v", info)
	}
}

func TestSessionValues(t *testing.T) {
	session := NewSession(nil)
	session.Set(Key("demo"), "value")
	value, ok := session.Get(Key("demo"))
	if !ok || value != "value" {
		t.Fatalf("Get = %v,%v", value, ok)
	}
}

func TestSessionGeoForIdentity(t *testing.T) {
	session := NewSession(model.GeoTable{"c50s1": {Country: "日本", City: "东京"}})
	node := &model.Node{Name: "JMS@c50s1.example.com:443", Server: "c50s1.example.com"}
	info, ok := session.GeoFor(node)
	if !ok || info.City != "东京" {
		t.Fatalf("应按服务标识回退查找: %+v", info)
	}
}

func TestSessionRenames(t *testing.T) {
	session := NewSession(nil)
	session.AddRename("old", "new")
	session.AddRename("old", "new")
	got := session.Renames()
	if len(got) != 1 || got["old"] != "new" {
		t.Fatalf("改名映射异常: %+v", got)
	}
}

func TestNilSession(t *testing.T) {
	var session *Session
	if _, ok := session.Geo("1.1.1.1"); ok {
		t.Fatal("nil Session 不应返回数据")
	}
	session.SetGeo("1.1.1.1", model.GeoInfo{})
	session.Set(Key("k"), 1)
	if _, ok := session.Get(Key("k")); ok {
		t.Fatal("nil Session 不应保存数据")
	}
}
