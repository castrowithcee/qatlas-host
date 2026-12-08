package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

const (
	testTimerDropIn = "etc/systemd/system/apt-daily-upgrade.timer.d/50-qhost.conf"
	testOwnConf     = "etc/apt/apt.conf.d/52qhost-unattended-upgrades"
)

// useUpdatesHost points the automatic updates at an invented Debian host below a temporary root. With setUp the
// drop-in of qhost exists. It returns the root and the systemctl calls the host saw.
func useUpdatesHost(t *testing.T, setUp bool) (string, *[]string) {
	t.Helper()
	root := t.TempDir()
	put := func(p, content string) {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, p), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("etc/os-release", "ID=debian\n")
	if setUp {
		put(testTimerDropIn, "# Written by qhost.\n[Timer]\nOnCalendar=\nOnCalendar=Mon *-*-* 03:00:00\n")
		put(testOwnConf, "// Written by qhost. select: security\n")
	}
	var calls []string
	run := func(_ context.Context, name string, args ...string) ([]byte, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		if args[0] != "show" {
			return nil, nil
		}
		data, _ := os.ReadFile(filepath.Join(root, testTimerDropIn))
		var out string
		for _, l := range strings.Split(string(data), "\n") {
			if v, ok := strings.CutPrefix(l, "OnCalendar="); ok && v != "" {
				out = "{ OnCalendar=" + v + " ; next_elapse=n/a }"
			}
		}
		return []byte("TimersCalendar=" + out + "\n"), nil
	}
	old := updatesHost
	updatesHost = func() hostchange.AutoHost {
		return hostchange.AutoHost{Root: root, Env: pkgmgr.Env{FS: os.DirFS(root), Run: run}}
	}
	t.Cleanup(func() { updatesHost = old })
	return root, &calls
}

func TestScheduleSetMovesTheTimerOfTheAutomaticUpdates(t *testing.T) {
	useHostWindow(t)
	root, calls := useUpdatesHost(t, true)
	own := readFileOrFail(t, filepath.Join(root, testOwnConf))
	// The place after midnight: anchor 23:00 with a 2h gap puts the updates at 03:00 on the next weekday.
	if code, _, stderr := run(t, "schedule", "set", "--anchor", "23:00", "--days", "mon,fri", "--zone", "UTC"); code != 0 {
		t.Fatalf("schedule set: %d %s", code, stderr)
	}
	want := "# Written by qhost.\n[Timer]\nOnCalendar=\nOnCalendar=Tue,Sat *-*-* 03:00:00 UTC\nRandomizedDelaySec=0\nPersistent=false\n"
	if got := readFileOrFail(t, filepath.Join(root, testTimerDropIn)); got != want {
		t.Errorf("drop-in\n%s\nwant\n%s", got, want)
	}
	if got := readFileOrFail(t, filepath.Join(root, testOwnConf)); got != own {
		t.Errorf("the setting changed:\n%s", got)
	}
	if len(*calls) < 2 || (*calls)[0] != "systemctl daemon-reload" || !strings.HasPrefix((*calls)[1], "systemctl restart -- apt-daily-upgrade.timer") {
		t.Errorf("calls = %q", *calls)
	}
}

func TestScheduleSetWithoutTheDropInChangesNothingAround(t *testing.T) {
	useHostWindow(t)
	root, calls := useUpdatesHost(t, false)
	if code, _, stderr := run(t, "schedule", "set", "--anchor", "01:30"); code != 0 {
		t.Fatalf("schedule set: %d %s", code, stderr)
	}
	if _, err := os.Lstat(filepath.Join(root, testTimerDropIn)); err == nil {
		t.Error("the drop-in was created")
	}
	if len(*calls) != 0 {
		t.Errorf("systemctl ran: %q", *calls)
	}
}

func TestScheduleShowSaysSetUpOnceTheDropInExists(t *testing.T) {
	useHostWindow(t)
	useUpdatesHost(t, true)
	_, out, _ := run(t, "schedule", "show", "--output", "json")
	rows := windowRowsOf(t, out)
	if rows[2]["place"] != "host-updates" || rows[2]["status"] != "set up" || rows[0]["status"] != "not set up yet" {
		t.Errorf("rows = %v", rows)
	}
}

func readFileOrFail(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestWindowSetMovesTheTimerOfTheAutomaticUpdates(t *testing.T) {
	useHostWindow(t)
	root, calls := useUpdatesHost(t, true)
	own := readFileOrFail(t, filepath.Join(root, testOwnConf))
	if code, _, stderr := run(t, "window", "set", "--start", "01:00", "--days", "mon,fri", "--zone", "UTC"); code != 0 {
		t.Fatalf("window set: %d %s", code, stderr)
	}
	// The deployment place lies at 01:00, so the updates place, one gap later, starts at 03:00.
	if got := readFileOrFail(t, filepath.Join(root, testTimerDropIn)); !strings.Contains(got, "OnCalendar=Mon,Fri *-*-* 03:00:00 UTC\n") {
		t.Errorf("drop-in\n%s", got)
	}
	if got := readFileOrFail(t, filepath.Join(root, testOwnConf)); got != own {
		t.Errorf("the setting changed:\n%s", got)
	}
	if len(*calls) < 2 || (*calls)[0] != "systemctl daemon-reload" {
		t.Errorf("calls = %q", *calls)
	}
}

func TestWindowSetWithoutTheDropInTouchesNoTimer(t *testing.T) {
	useHostWindow(t)
	_, calls := useUpdatesHost(t, false)
	if code, _, stderr := run(t, "window", "set", "--start", "01:00"); code != 0 {
		t.Fatalf("window set: %d %s", code, stderr)
	}
	if len(*calls) != 0 {
		t.Errorf("systemctl ran: %q", *calls)
	}
}
