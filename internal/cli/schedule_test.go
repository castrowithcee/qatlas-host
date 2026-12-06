package cli

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/window"
)

func TestScheduleShowDerivesTheSchedulesFromTheHostWindow(t *testing.T) {
	file := useHostWindow(t)
	if _, err := window.SetHost(file, "", window.Change{Zone: ptr("UTC"), Start: ptr(180), Days: ptr(window.Days(1<<1 | 1<<4))}); err != nil {
		t.Fatal(err)
	}
	code, out, stderr := run(t, "schedule", "show", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, %s", code, stderr)
	}
	rows := windowRowsOf(t, out)
	want := []struct{ place, start, status string }{{"backup", "01:00", "not set up yet"}, {"deployment", "03:00", "deploy services follow it"}, {"host-updates", "05:00", "not set up yet"}}
	for i, w := range want {
		if rows[i]["place"] != w.place || rows[i]["start"] != w.start || rows[i]["status"] != w.status || rows[i]["days"] != "mon,thu" {
			t.Errorf("row %d = %v, want %+v", i, rows[i], w)
		}
	}
	if rows[1]["duration"] != "2h" {
		t.Errorf("deployment = %v", rows[1])
	}
}

func TestWindowSetMovesTheAnchorAndScheduleSetWritesTheWindow(t *testing.T) {
	file := useHostWindow(t)
	if code, _, stderr := run(t, "window", "set", "--start", "04:00", "--zone", "UTC"); code != 0 {
		t.Fatalf("window set: %d %s", code, stderr)
	}
	_, out, _ := run(t, "schedule", "show", "--output", "json")
	if rows := windowRowsOf(t, out); rows[0]["start"] != "02:00" || rows[1]["start"] != "04:00" || rows[2]["start"] != "06:00" {
		t.Fatalf("rows = %v", rows)
	}
	if code, _, stderr := run(t, "schedule", "set", "--anchor", "01:30", "--gap", "90m"); code != 0 {
		t.Fatalf("schedule set: %d %s", code, stderr)
	}
	if w, _, _ := window.ReadHost(file); w.Start != 3*60 || w.Duration.Hours() != 2 {
		t.Fatalf("host window = %+v, want 03:00 for 2h", w)
	}
}

func TestScheduleSetNeedsRootAndAValue(t *testing.T) {
	useHostWindow(t)
	windowEuid = func() int { return 1000 }
	if code, _, stderr := run(t, "schedule", "set", "--gap", "1h"); code == 0 || !strings.Contains(stderr, "needs root") {
		t.Fatalf("code %d, %s", code, stderr)
	}
	if code, _, _ := run(t, "schedule", "set"); code == 0 {
		t.Fatal("set without a part succeeded")
	}
	windowEuid = func() int { return 0 }
	if code, _, _ := run(t, "schedule", "set", "--gap", "10m"); code == 0 {
		t.Fatal("a gap below the limit was accepted")
	}
}
