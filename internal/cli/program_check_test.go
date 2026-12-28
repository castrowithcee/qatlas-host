package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/programcheck"
)

// useProgramCheckHost puts the timer of the comparison below a temporary root, unless timer is empty. It returns the path of
// the timer and the systemctl calls the host saw; show is what systemctl show prints.
func useProgramCheckHost(t *testing.T, timer string, show ...string) (string, *[]string) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, programcheck.TimerPath)
	if timer != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(timer), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var calls []string
	run := func(_ context.Context, name string, args ...string) ([]byte, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		if strings.Contains(strings.Join(args, " "), "TimersCalendar") {
			data, _ := os.ReadFile(path)
			_, rest, _ := strings.Cut(string(data), "OnCalendar=")
			at, _, _ := strings.Cut(rest, "\n")
			return []byte("TimersCalendar={ OnCalendar=" + at + " ; next_elapse=n/a }\n"), nil
		}
		return []byte(strings.Join(show, "\n") + "\n"), nil
	}
	old := programCheckHost
	programCheckHost = func() (string, pkgmgr.Env) { return root, pkgmgr.Env{Run: run} }
	t.Cleanup(func() { programCheckHost = old })
	return path, &calls
}

func TestScheduleSetMovesTheTimerOfTheProgramCheck(t *testing.T) {
	useHostWindow(t)
	path, calls := useProgramCheckHost(t, programcheck.Timer("*-*-* 07:00:00"))
	if code, _, stderr := run(t, "schedule", "set", "--anchor", "20:00", "--gap", "1h", "--days", "mon", "--zone", "UTC"); code != 0 {
		t.Fatalf("schedule set: %d %s", code, stderr)
	}
	if got, want := readFileOrFail(t, path), programcheck.Timer("*-*-* 23:00:00 UTC"); got != want {
		t.Errorf("timer\n%s\nwant\n%s", got, want)
	}
	if len(*calls) != 4 || (*calls)[2] != "systemctl restart -- "+programcheck.TimerUnit {
		t.Errorf("calls = %q", *calls)
	}
	if code, _, stderr := run(t, "window", "set", "--start", "03:00"); code != 0 || !strings.Contains(readFileOrFail(t, path), "OnCalendar=*-*-* 05:00:00 UTC\n") {
		t.Errorf("window set: %d %s\n%s", code, stderr, readFileOrFail(t, path))
	}
}

func TestHostSecurityCheckStartsTheUnitOnce(t *testing.T) {
	old := hostEnv.euid
	t.Cleanup(func() { hostEnv.euid = old })
	hostEnv.euid = func() int { return 0 }
	for show, want := range map[string]string{"ActiveState=inactive": "started", "ActiveState=inactive\nJob=7": "waiting", "ActiveState=activating": "running"} {
		_, calls := useProgramCheckHost(t, "", "LoadState=loaded", show)
		code, out, stderr := run(t, "host", "security", "check", "--output", "json")
		started := (*calls)[len(*calls)-1] == "systemctl start --no-block -- "+programcheck.ServiceUnit
		if code != 0 || !strings.Contains(out, `"state":"`+want+`"`) || started != (want == "started") {
			t.Errorf("%q: %d, %s %s, calls %q", show, code, out, stderr, *calls)
		}
	}
	useProgramCheckHost(t, "", "LoadState=not-found")
	if code, _, stderr := run(t, "host", "security", "check"); code == 0 || !strings.Contains(stderr, "sudo qhost doctor") {
		t.Errorf("without the unit: %d %s", code, stderr)
	}
	hostEnv.euid = func() int { return 1000 }
	_, calls := useProgramCheckHost(t, "")
	for _, args := range [][]string{{"host", "security", "check"}, {"program-check"}} {
		if code, _, _ := run(t, args...); code == 0 || len(*calls) != 0 {
			t.Errorf("%v without root: %d, calls %q", args, code, *calls)
		}
	}
}
