package hostchange

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// borgRepo is the repository of the old backups with borg in these tests; adopt gives it to the target.
const borgRepo = "/srv/restic-repo"

func TestBackupAdoptTakesOverBorgByTimerAndUndoGivesItBack(t *testing.T) {
	f := newAdoptFixture(t)
	f.write(t, "/etc/systemd/system/nightly.timer", "[Timer]\nOnCalendar=daily\n")
	f.write(t, "/etc/systemd/system/nightly.service", "[Service]\nExecStart=/usr/bin/borg create "+borgRepo+"::old-{now} /etc\n")
	f.w.enabled["nightly.timer"] = true
	fd := f.finding(t)
	res, err := f.adopt(t, fd, f.w.repoKey)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	if st, err := readBackupTargets(); err != nil || st.Targets["old"].Program() != backuptarget.ToolBorg {
		t.Fatalf("targets %+v %v", st.Targets, err)
	}
	calls := strings.Join(f.w.calls, "\n")
	if !strings.Contains(calls, "/bin/sh -c") || !strings.Contains(calls, "borg --bypass-lock list --short --last 1") {
		t.Errorf("the key is not checked with borg:\n%s", calls)
	}
	// The retention and the lists of qhost touch only its own archives, so the archives of the old backup stay.
	service := f.read(t, backuprun.ServicePath)
	for _, want := range []string{" prune --glob-archives \"" + backuptarget.Tag + "-$$h-", "borg list --json --format '{hostname}' --glob-archives '" + backuptarget.Tag + "-*'"} {
		if !strings.Contains(service, want) {
			t.Errorf("the service lacks %q:\n%s", want, service)
		}
	}
	if f.w.enabled["nightly.timer"] || !f.w.enabled[backuprun.TimerUnit] {
		t.Errorf("enabled %v", f.w.enabled)
	}
	f.noKey(t, f.w.repoKey)
	if _, err := f.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if !f.w.enabled["nightly.timer"] || f.w.enabled[backuprun.TimerUnit] {
		t.Errorf("enabled after undo %v", f.w.enabled)
	}
	f.unchanged(t)
}

func TestBackupAdoptTakesOverBorgmaticByCronAndLeavesItsConfiguration(t *testing.T) {
	f := newAdoptFixture(t)
	if err := os.MkdirAll(f.host.path("/etc/borgmatic"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := "repositories:\n  - path: " + borgRepo + "\n"
	f.write(t, "/etc/borgmatic/config.yaml", config)
	cron := "0 2 * * * root borgmatic --verbosity 0\n"
	f.write(t, "/etc/cron.d/borgmatic", cron)
	fd := f.finding(t)
	if fd.Tool != "borgmatic" || fd.Repository != borgRepo {
		t.Fatalf("finding %+v", fd)
	}
	res, err := f.adopt(t, fd, f.w.repoKey)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	if got := f.read(t, "/etc/cron.d/borgmatic"); got != cronMark(fd.ID)+cron {
		t.Errorf("cron file:\n%s", got)
	}
	if _, err := f.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if f.read(t, "/etc/cron.d/borgmatic") != cron || f.read(t, "/etc/borgmatic/config.yaml") != config {
		t.Error("the cron file is not back or the configuration of borgmatic changed")
	}
	f.unchanged(t)
}

func TestBackupAdoptOfBorgWithAWrongKeyChangesNothing(t *testing.T) {
	f := newAdoptFixture(t)
	cron := "0 2 * * * root borg create " + borgRepo + "::old-{now} /etc\n"
	f.write(t, "/etc/cron.d/borg", cron)
	res, err := f.adopt(t, f.finding(t), invented(t))
	if err != nil || res.Entry.Result != ResultRestored {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	if f.read(t, "/etc/cron.d/borg") != cron {
		t.Error("the cron file changed")
	}
	f.unchanged(t)
}

func TestBorgOpenScriptExplainsARepositoryItCannotTakeOver(t *testing.T) {
	for out, want := range map[string]string{
		"No key file for repository 0a1b found in /tmp/borg/keys.":                              "(keyfile)",
		"Warning: Attempting to access a previously unknown unencrypted repository!\nAborting.": "is not encrypted",
		"passphrase supplied in BORG_PASSCOMMAND is incorrect.":                                 "passphrase supplied",
	} {
		cmd := exec.Command("/bin/sh", "-c", borgOpenScript, "borg-open", "/bin/sh", "-c", `printf '%s\n' "$1"; exit 2`, "borg", out)
		got, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 2 || !strings.Contains(string(got), want) || !strings.Contains(string(got), out) {
			t.Errorf("%q: %v %q", out, err, got)
		}
	}
	if got, err := exec.Command("/bin/sh", "-c", borgOpenScript, "borg-open", "echo", "qhost-1").CombinedOutput(); err != nil || string(got) != "qhost-1\n" {
		t.Errorf("a repository that opens: %v %q", err, got)
	}
}
