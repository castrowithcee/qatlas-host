package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// useBackupHost points the regular backup at a temporary root; with setUp its timer exists. It returns the root and
// the systemctl calls the host saw.
func useBackupHost(t *testing.T, setUp bool) (string, *[]string) {
	t.Helper()
	root := t.TempDir()
	timer := filepath.Join(root, backuprun.TimerPath)
	if err := os.MkdirAll(filepath.Dir(timer), 0o755); err != nil {
		t.Fatal(err)
	}
	if setUp {
		if err := os.WriteFile(timer, []byte(backuprun.Timer("Mon *-*-* 01:00:00")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var calls []string
	run := func(_ context.Context, name string, args ...string) ([]byte, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		if args[0] != "show" {
			return nil, nil
		}
		data, _ := os.ReadFile(timer)
		for _, l := range strings.Split(string(data), "\n") {
			if v, ok := strings.CutPrefix(l, "OnCalendar="); ok {
				return []byte("TimersCalendar={ OnCalendar=" + v + " ; next_elapse=n/a }\n"), nil
			}
		}
		return nil, nil
	}
	old := backupHost
	backupHost = func() hostchange.BackupHost { return hostchange.BackupHost{Root: root, Env: pkgmgr.Env{Run: run}} }
	t.Cleanup(func() { backupHost = old })
	return root, &calls
}

func TestScheduleSetMovesTheTimerOfTheRegularBackup(t *testing.T) {
	useHostWindow(t)
	root, calls := useBackupHost(t, true)
	if code, _, stderr := run(t, "schedule", "set", "--anchor", "23:30", "--days", "mon,fri", "--zone", "UTC"); code != 0 {
		t.Fatalf("schedule set: %d %s", code, stderr)
	}
	if got := readFileOrFail(t, filepath.Join(root, backuprun.TimerPath)); got != backuprun.Timer("Mon,Fri *-*-* 23:30:00 UTC") {
		t.Errorf("timer\n%s", got)
	}
	if len(*calls) < 2 || (*calls)[1] != "systemctl restart -- qhost-backup.timer" {
		t.Errorf("calls = %q", *calls)
	}
	_, out, _ := run(t, "schedule", "show", "--output", "json")
	if rows := windowRowsOf(t, out); rows[0]["place"] != "backup" || rows[0]["status"] != "set up" || rows[2]["status"] != "not set up yet" {
		t.Errorf("rows = %v", rows)
	}
}
