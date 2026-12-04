package service

import (
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

func TestGroupItemsNamesAGroupOnce(t *testing.T) {
	rules := &stacks.Rules{Update: stacks.Update{Groups: map[string][]string{"acme": {"A_VERSION", "B_VERSION"}}}}
	item := func(v, cur string) engine.UpdateItem {
		return engine.UpdateItem{Variable: v, Current: cur, Selected: "2.0.0", Status: engine.UpdateAvailable}
	}
	got := groupItems([]engine.UpdateItem{item("A_VERSION", "1.0.0"), item("DB_VERSION", "5.0.0"), item("B_VERSION", "1.0.0"), item("C_VERSION", "1.0.0")}, rules)
	want := []engine.UpdateItem{item("A_VERSION,B_VERSION", "1.0.0"), item("DB_VERSION", "5.0.0"), item("C_VERSION", "1.0.0")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if got := groupItems(want, nil); !reflect.DeepEqual(got, want) {
		t.Fatalf("without settings: %+v", got)
	}
}
