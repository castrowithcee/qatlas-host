package cli

import (
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestAStopOutsideNamesTheTimeTheContainersAndTheWayBack(t *testing.T) {
	o := &control.OutsideStopInfo{Since: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), Whole: true,
		Containers: []control.OutsideContainerInfo{{Service: "app", Name: "web-app-1"}, {Service: "db", Removed: true}}}
	want := "stopped outside qhost since 2030-01-02T03:04:05Z; start with 'qhost stack start web'; containers: web-app-1, db (removed)"
	if got := outsideStatus("web", o); got != want {
		t.Errorf("status %q", got)
	}
	o.Whole = false
	if got := outsideState("web", o); got != "partly stopped outside qhost since 2030-01-02T03:04:05Z; start with 'qhost stack start web'" {
		t.Errorf("state %q", got)
	}
}
