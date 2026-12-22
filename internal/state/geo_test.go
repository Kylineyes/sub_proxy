package state

import (
	"testing"

	"jmsproxy/internal/model"
)

func TestGeoMerge(t *testing.T) {
	store := NewStore(newConfig())
	store.SetGeo("t", model.GeoTable{"1.1.1.1": {Country: "Japan"}})
	store.SetGeo("t", model.GeoTable{"c50s1": {Country: "美国"}})
	store.Update("t", model.FormatV2Ray, "a1", &model.Subscription{Nodes: []*model.Node{newNode("n1", "1.1.1.1")}})
	snap, _ := store.Snapshot("t", model.FormatV2Ray)
	if snap.Geo["1.1.1.1"].Country != "Japan" || snap.Geo["c50s1"].Country != "美国" {
		t.Fatalf("地理信息应合并保存: %+v", snap.Geo)
	}
}

func TestGeoSnapshot(t *testing.T) {
	store := NewStore(newConfig())
	store.SetGeo("t", model.GeoTable{"1.1.1.1": {Country: "Japan", City: "Tokyo"}})
	store.Update("t", model.FormatV2Ray, "a1", &model.Subscription{
		Nodes: []*model.Node{newNode("n1", "1.1.1.1")},
	})
	snap, ok := store.Snapshot("t", model.FormatV2Ray)
	if !ok {
		t.Fatal("应有快照")
	}
	if info, ok := snap.Geo["1.1.1.1"]; !ok || info.Country != "Japan" {
		t.Fatalf("快照应包含地理信息: %+v", snap.Geo)
	}
}
