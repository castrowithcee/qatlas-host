package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-kit/i18n"
)

// observeBackend has a running observation on the second stack: an update of APP_VERSION that ends at 12:00.
func observeBackend() *fakeBackend {
	b := demoBackend()
	b.status.Engine.Stacks[1].Observe = &control.ObserveInfo{Commit: strings.Repeat("b", 40), Since: at(30, 11, 0),
		Until: at(30, 12, 0), Variable: "APP_VERSION", FromVersion: "1.0.0", ToVersion: "2.0.0"}
	return b
}

// observeModel pins the clock to 35 minutes before the end of the observation.
func observeModel(t *testing.T, lang i18n.Lang, b *fakeBackend, width, rows int) *Model {
	t.Helper()
	m := newTestModel(t, lang, b, width, rows)
	m.now = func() time.Time { return at(30, 11, 25) }
	return m
}

func TestObservationShowsInTableAndDetail(t *testing.T) {
	for _, tt := range []struct {
		lang        i18n.Lang
		table, left string
		step        string
		sentence    string
	}{
		{i18n.English, "observed until 12:00", "until 12:00, 35 min left", "APP_VERSION from 1.0.0 to 2.0.0", "rolls the update back with the backup"},
		{i18n.German, "beobachtet bis 12:00", "bis 12:00, noch 35 Min.", "APP_VERSION von 1.0.0 auf 2.0.0", "rollt Qatlas Host das Update mit dem Backup zurück"},
	} {
		m := observeModel(t, tt.lang, observeBackend(), wideWidth, detailRows)
		contains(t, m, tt.table)
		send(m, "down", "enter")
		contains(t, m, tt.left, tt.step, tt.sentence)
	}
}

func TestObservationWithoutFromVersionShowsTheTarget(t *testing.T) {
	b := observeBackend()
	b.status.Engine.Stacks[1].Observe.FromVersion = ""
	m := observeModel(t, i18n.English, b, wideWidth, detailRows)
	send(m, "down", "enter")
	contains(t, m, "APP_VERSION to 2.0.0")
}

func TestRunAndFailureOutrankObservationInTheState(t *testing.T) {
	for _, st := range []control.StackStatus{
		{ActiveRun: "r1", Observe: &control.ObserveInfo{Until: at(30, 12, 0)}},
		{Failure: &control.FailureInfo{Kind: "exited"}, Observe: &control.ObserveInfo{Until: at(30, 12, 0)}},
		{LastRun: "failed", Observe: &control.ObserveInfo{Until: at(30, 12, 0)}},
	} {
		if got := stateOf(st); got == stateObserving {
			t.Errorf("%+v shows the observation", st)
		}
	}
	if got := stateOf(control.StackStatus{Deployed: "x", Observe: &control.ObserveInfo{Until: at(30, 12, 0)}}); got != stateObserving {
		t.Errorf("state = %v", got)
	}
}

func TestRemainingTextRoundsUp(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
	for d, want := range map[time.Duration]string{-time.Minute: "1 min", time.Second: "1 min", 61 * time.Second: "2 min",
		60 * time.Minute: "1 h", 90 * time.Minute: "1 h 30 min"} {
		if got := remainingText(m.text, d); got != want {
			t.Errorf("%v = %q, want %q", d, got, want)
		}
	}
}

func TestGoldenObservationTable(t *testing.T) {
	goldenObserve(t, "stacks.observe", nil)
}

func TestGoldenObservationDetail(t *testing.T) {
	goldenObserve(t, "detail.observe", []string{"down", "enter"})
}

func goldenObserve(t *testing.T, prefix string, keys []string) {
	t.Helper()
	for name, lang := range goldenLangs {
		for size, width := range goldenSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := observeModel(t, lang, observeBackend(), width, detailRows)
				send(m, keys...)
				screen := m.render()
				checkScreen(t, screen, width, detailRows)
				checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}
