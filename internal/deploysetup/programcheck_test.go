package deploysetup

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/filecheck"
	"github.com/castrowithcee/qatlas-host/internal/host/programcheck"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
	"github.com/castrowithcee/qatlas-host/packaging"
)

func TestRefreshProgramCheckFollowsTheSchedule(t *testing.T) {
	f, calls := helperHost(t, false)
	if err := f.host.RefreshProgramCheck(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.read(programcheck.ServicePath) != string(packaging.ProgramCheckUnit) || f.read(HeavyTurnUnitPath()) != string(packaging.HeavyTurnUnit) ||
		!strings.Contains(f.read(programcheck.TimerPath), "\nOnCalendar=*-*-* 07:00:00\n") {
		t.Fatalf("units not written as shipped, timer:\n%s", f.read(programcheck.TimerPath))
	}
	if got, want := strings.Join(*calls, "|"), "systemctl daemon-reload|systemctl enable --now qhost-program-check.timer"; got != want {
		t.Fatalf("commands %q, want %q", got, want)
	}
	f, calls = helperHost(t, true)
	f.put(schedule.FilePath, `{"schema":1,"days":["mon"],"anchor":"22:00","gap":"1h","duration":"2h","zone":"UTC"}`)
	f.put("/etc/qhost-deploy/window.json", `{"schema":1,"days":["mon"],"start":"23:00","duration":"2h","zone":"UTC"}`)
	if err := f.host.RefreshProgramCheck(context.Background()); err != nil {
		t.Fatal(err)
	}
	// Every day, although the schedule has one day only.
	if got := f.read(programcheck.TimerPath); !strings.Contains(got, "\nOnCalendar=*-*-* 01:00:00 UTC\n") {
		t.Fatalf("timer:\n%s", got)
	}
	*calls = nil
	if err := f.host.RefreshProgramCheck(context.Background()); err != nil || len(*calls) != 0 {
		t.Fatalf("a current host changed: %v %v", err, *calls)
	}
	// A schedule that cannot be read leaves the timer alone.
	f.put(schedule.FilePath, "damaged")
	if err := f.host.RefreshProgramCheck(context.Background()); err != nil || len(*calls) != 0 {
		t.Fatalf("a damaged schedule changed the units: %v %v", err, *calls)
	}
}

func TestRefreshFileCheckFollowsTheSchedule(t *testing.T) {
	f, calls := helperHost(t, false)
	if err := f.host.RefreshFileCheck(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.read(filecheck.ServicePath) != string(packaging.FileCheckUnit) || !strings.Contains(f.read(filecheck.TimerPath), "\nOnCalendar=*-*-* 07:30:00\n") {
		t.Fatalf("units not written as shipped, timer:\n%s", f.read(filecheck.TimerPath))
	}
	if got, want := strings.Join(*calls, "|"), "systemctl daemon-reload|systemctl enable --now qhost-file-check.timer"; got != want {
		t.Fatalf("commands %q, want %q", got, want)
	}
	// The unit names the paths of the package as text.
	for _, want := range []string{"\nConditionPathExists=" + filecheck.ConfigPath + "\n", "\nStateDirectory=" + strings.TrimPrefix(filecheck.StateDir, "/var/lib/") + "\n"} {
		if !strings.Contains(string(packaging.FileCheckUnit), want) {
			t.Errorf("the unit lacks %q", want)
		}
	}
}
