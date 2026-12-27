package programcheck

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
)

func TestStartAsksOnlyWhenNoRunIsThere(t *testing.T) {
	for name, tc := range map[string]struct {
		show    string
		want    State
		started bool
		fails   bool
	}{
		"idle":            {"LoadState=loaded\nActiveState=inactive\n", Idle, true, false},
		"idle after fail": {"LoadState=loaded\nActiveState=failed\nJob=0\n", Idle, true, false},
		"waiting":         {"LoadState=loaded\nActiveState=inactive\nJob=812\n", Waiting, false, false},
		"running":         {"LoadState=loaded\nActiveState=activating\nJob=812\n", Running, false, false},
		"not set up":      {"LoadState=not-found\nActiveState=inactive\n", "", false, true},
	} {
		var asked []string
		got, err := Start(context.Background(), func(_ context.Context, args ...string) ([]byte, error) {
			asked = append(asked, strings.Join(args, " "))
			return []byte(tc.show), nil
		}, ServiceUnit)
		if got != tc.want || (err != nil) != tc.fails || slices.Contains(asked, "start --no-block -- "+ServiceUnit) != tc.started {
			t.Errorf("%s: %q, %v, asked %q", name, got, err, asked)
		}
	}
}

func TestTheUnitsAreThoseOfQhost(t *testing.T) {
	if !ownunits.Is(ServiceUnit) || !strings.Contains(Timer("Mon *-*-* 07:00:00"), "\nOnCalendar=Mon *-*-* 07:00:00\n") {
		t.Errorf("%s, %s", ServiceUnit, Timer("x"))
	}
}
