package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

// The timer of the automatic updates takes the weekdays of the place Updates of the host, which lie on the next
// day when the place lies after midnight.
func TestAutoSetupTimerFollowsThePlaceAfterMidnight(t *testing.T) {
	s := schedule.Schedule{Days: 1<<time.Monday | 1<<time.Friday, Anchor: 22 * 60, Gap: 2 * time.Hour, Duration: time.Hour, Zone: "Europe/Berlin"}
	place := s.Places()[2]
	if place.Name != schedule.PlaceHostUpdates || place.Days != window.Days(1<<time.Tuesday|1<<time.Saturday) || place.Start != 2*60 {
		t.Fatalf("place %+v", place)
	}
	days := place.Days.Names()
	for i := range days {
		days[i] = strings.ToLower(days[i])
	}
	reg := hostchange.NewRegistry()
	host := hostchange.AutoHost{Env: pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\n")}}}}
	if err := hostchange.RegisterAutoUpdateActions(reg, host); err != nil {
		t.Fatal(err)
	}
	plan, err := reg.Describe(hostchange.ActionUpdatesAutoSetup, hostchange.AutoSetupArgs(hostchange.AutoSetupRequest{
		Select: pkgmgr.SelectAll, Days: days, Start: place.Start, Zone: s.Zone}), nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range plan.Commands {
		var in struct{ Content []byte }
		if json.Unmarshal(c.Secret, &in) == nil && strings.Contains(string(in.Content), "OnCalendar=Tue,Sat *-*-* 02:00:00 Europe/Berlin\n") {
			found = true
		}
	}
	if !found {
		t.Errorf("no drop-in with the time of the place: %v", plan.Commands)
	}
}
