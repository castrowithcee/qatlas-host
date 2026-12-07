package notifier_test

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func TestTheTableOfResolutionSettlesPairsOfTheSameSubject(t *testing.T) {
	failed := func(container string) notifier.Event {
		return notifier.Event{Type: notifier.EventContainerFailed, Stack: "web", Kind: "exited", Container: container}
	}
	recovered := func(container string) notifier.Event {
		return notifier.Event{Type: notifier.EventRecovered, Stack: "web", Kind: "exited", Container: container}
	}
	notReady := notifier.Event{Type: notifier.EventNotReady, Stack: "web"}
	ready := notifier.Event{Type: notifier.EventReady, Stack: "web"}
	elsewhere := ready
	elsewhere.Instance = "example-alice"
	ofRun, withCause := notReady, failed("a")
	ofRun.Run, withCause.Cause = "r1", notifier.CauseOOM
	host := notifier.Event{Type: notifier.EventNotReady, Subject: notifier.Subject{Area: "disk", Name: "/srv"}}
	hostBack := notifier.Event{Type: notifier.EventReady, Subject: host.Subject}
	for name, c := range map[string]struct {
		evs  []notifier.Event
		want []bool
	}{
		"failed and recovered":           {[]notifier.Event{failed("a"), recovered("a")}, []bool{true, true}},
		"not ready and ready":            {[]notifier.Event{notReady, failed("a"), ready}, []bool{true, false, true}},
		"back and forth":                 {[]notifier.Event{failed("a"), recovered("a"), failed("a"), recovered("a")}, []bool{true, true, true, true}},
		"failed again at the end":        {[]notifier.Event{failed("a"), recovered("a"), failed("a")}, []bool{true, true, false}},
		"two failures, one recovery":     {[]notifier.Event{failed("a"), failed("a"), recovered("a")}, []bool{true, true, true}},
		"another container":              {[]notifier.Event{failed("a"), recovered("b")}, []bool{false, false}},
		"recovery first":                 {[]notifier.Event{recovered("a"), failed("a")}, []bool{false, false}},
		"another engine":                 {[]notifier.Event{notReady, elsewhere}, []bool{false, false}},
		"a run's not-ready stays":        {[]notifier.Event{ofRun, ready}, []bool{false, false}},
		"a failure with a cause settles": {[]notifier.Event{withCause, recovered("a")}, []bool{true, true}},
		"a subject of another area":      {[]notifier.Event{host, notReady, hostBack}, []bool{true, false, true}},
		"other events never settle":      {[]notifier.Event{{Type: notifier.EventFailed, Stack: "web"}, {Type: notifier.EventSucceeded, Stack: "web"}}, []bool{false, false}},
	} {
		if got := notifier.Settled(c.evs); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestATableCellCannotBreakTheTable(t *testing.T) {
	long := strings.Repeat("x", 500)
	evs := []notifier.Event{
		{Type: notifier.EventNotReady, Stack: "web\nstack evil | ready | 2026-01-01T00:00:00Z"},
		{Type: notifier.EventNotReady, Stack: long},
		{Type: notifier.EventNotReady, Subject: notifier.Subject{Area: "disk", Name: "/srv *bold*"}},
	}
	text := notifier.DigestText(evs, time.Date(2026, 5, 4, 3, 1, 0, 0, time.UTC))
	lines := strings.Split(text, "\n")
	if len(lines) != 4 {
		t.Fatalf("%d lines: %q", len(lines), text)
	}
	for _, l := range lines {
		if strings.Count(l, " | ") != 2 {
			t.Errorf("row with other columns: %q", l)
		}
	}
	if !strings.HasPrefix(lines[1], "stack web stack evil ¦ ready ¦ 2026-01-01T00:00:00Z | not ready |") {
		t.Errorf("row = %q", lines[1])
	}
	if cell := lines[2][:strings.Index(lines[2], " | ")]; utf8.RuneCountInString(cell) != 120 || !strings.HasSuffix(cell, "…") {
		t.Errorf("long cell = %q", cell)
	}
	if !strings.HasPrefix(lines[3], "disk /srv *bold* | not ready |") {
		t.Errorf("row = %q", lines[3])
	}
}
