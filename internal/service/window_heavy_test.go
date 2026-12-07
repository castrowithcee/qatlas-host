package service_test

import (
	"context"
	"math/rand/v2"
	"strconv"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/heavy"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

func TestWindowWaitsForTheHeavyTaskBeforeAndNamesIt(t *testing.T) {
	line := heavy.Line{Name: "qhost-heavy-test-" + strconv.FormatUint(rand.Uint64(), 36)}
	held, err := line.Take(context.Background(), heavy.Backup, testwait.Deadline(time.Hour), nil)
	if err != nil || !held.Held() {
		t.Fatalf("the test cannot hold the line: %v", err)
	}
	defer held.Release()
	h, clock, _ := windowHarness(t, &fakeDeployer{}, nil, func(c *service.Config) { c.HeavyLine = line.Name })
	if err := h.call(control.WindowSetCommand, control.WindowSetArgs{Start: "12:30", Duration: "1h"}, nil); err != nil {
		t.Fatal(err)
	}
	clock.awaitTimer(t, noon.Add(30*time.Minute))
	clock.Advance(30 * time.Minute)
	awaitWaiting(t, h, "backup")
	var st control.StatusResult
	if err := h.call(control.StatusCommand, nil, &st); err != nil {
		t.Fatal(err)
	}
	if st.Window == nil || !st.Window.Running || st.Window.WaitingFor != "backup" {
		t.Fatalf("status does not name the backup the window waits for: %+v", st.Window)
	}
	held.Release()
	h.advanceUntil(clock, heavy.DefaultPoll, "the window to run once the backup ended", func(st control.StatusResult) bool {
		return st.Window != nil && !st.Window.Running && st.Window.WaitingFor == "" && !st.Window.LastRun.IsZero()
	})
}

// awaitWaiting waits until window show names kind as what the running window waits for.
func awaitWaiting(t *testing.T, h *harness, kind string) {
	t.Helper()
	for deadline := testwait.Deadline(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var res control.WindowResult
		if err := h.call(control.WindowShowCommand, nil, &res); err != nil {
			t.Fatal(err)
		}
		if res.Running && res.WaitingFor == kind {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("window show does not name %s as what the window waits for: %+v", kind, res)
		}
	}
}
