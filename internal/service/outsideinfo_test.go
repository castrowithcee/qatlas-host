package service

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func TestTheStatusTellsAStopOutsideFromOneThroughQhost(t *testing.T) {
	since := time.Date(2026, 5, 4, 3, 2, 1, 0, time.UTC)
	mark := &engine.OutsideStop{Since: since, Whole: true, Containers: []engine.OutsideContainer{
		{ID: "1", Service: "app", Name: "web-app-1", Since: since}, {Service: "db", Removed: true, Since: since}}}
	snap := engine.Snapshot{State: engine.State{Stacks: map[string]engine.StackState{
		"web": {Deployed: strings.Repeat("a", 40), Outside: mark}, "zoo": {Deployed: strings.Repeat("a", 40), Stopped: &engine.Hold{Since: since}}}}}
	got := stackStatuses(snap)
	want := &control.OutsideStopInfo{Since: since, Whole: true, Containers: []control.OutsideContainerInfo{
		{Service: "app", Name: "web-app-1", Since: since}, {Service: "db", Removed: true, Since: since}}}
	if got[0].Stopped != nil || !reflect.DeepEqual(got[0].StoppedOutside, want) || got[1].Stopped == nil || got[1].StoppedOutside != nil {
		t.Fatalf("status = %+v", got)
	}
	if s := stationStackState(got[0]); s != control.StationStackStopped {
		t.Fatalf("state for a control station = %s", s)
	}
	mark.Whole = false
	if s := stationStackState(stackStatuses(snap)[0]); s != control.StationStackRunning {
		t.Fatalf("state for a control station of a part = %s", s)
	}
}

func TestAStopOutsideIsANoticeOfItsOwnKind(t *testing.T) {
	since := time.Date(2026, 5, 4, 3, 2, 1, 0, time.UTC)
	ev := MonitorEvent{Stack: "web", Kind: engine.StoppedOutside, Since: since, Time: since.Add(time.Minute),
		Outside: &engine.OutsideStop{Since: since, Whole: true}, Stopped: []engine.OutsideContainer{{Name: "web-app-1", Service: "app"}, {Service: "db"}, {ID: "9"}}}
	want := notifier.Event{Type: notifier.EventStoppedOutside, Stack: "web", WholeStack: true, Stopped: []string{"web-app-1", "db"},
		Since: since, Time: since.Add(time.Minute)}
	if got := stoppedOutsideEvent(ev); !reflect.DeepEqual(got, want) {
		t.Fatalf("event = %+v", got)
	}
	// it passes the bundling of recurring failures as it is and leaves no open failure behind
	var sent []MonitorEvent
	b := newFailureBundler(nil, func(e MonitorEvent) { sent = append(sent, e) }, nil, nil)
	b.event(ev)
	if len(sent) != 1 || len(b.told) != 0 {
		t.Fatalf("sent %+v, told %v", sent, b.told)
	}
}

func TestTheSnapshotOfTheSourcesHoldsTheWorkOfTheSourceThatOwnsTheStack(t *testing.T) {
	at := time.Date(2026, 5, 4, 3, 2, 1, 0, time.UTC)
	a, b := sourceConfig{ID: "a"}, sourceConfig{ID: "b"}
	snaps := []sourceSnapshot{
		{conf: a, snap: engine.Snapshot{Work: map[string][]engine.Span{"web": {{Start: at.Add(-time.Hour), End: at.Add(-time.Hour)}}}}},
		{conf: b, snap: engine.Snapshot{Work: map[string][]engine.Span{"web": {{Start: at}}}, Claims: map[string]uint64{"web": 3}}},
	}
	got := mergeSnapshots(snaps, map[string]*source{"web": {conf: b}})
	if !got.WorkedAt("web", at, 0) || got.WorkedAt("web", at.Add(-time.Hour), 0) || got.Claims["web"] != 3 {
		t.Fatalf("snapshot = %+v", got)
	}
}

func TestAContainerStoppedOutsideIsMarkedStopped(t *testing.T) {
	st := engine.StackState{Outside: &engine.OutsideStop{Containers: []engine.OutsideContainer{{ID: "a"}, {Service: "db"}}}}
	if !markedStopped(st, "a") || markedStopped(st, "b") || markedStopped(engine.StackState{}, "a") {
		t.Fatal("only the container stopped outside is marked")
	}
}
