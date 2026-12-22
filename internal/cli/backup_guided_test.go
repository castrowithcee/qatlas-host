package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

const guidedTargets = `{"format":1,"targets":{"disk":{"kind":"local","path":"/mnt/demo"}}}`

// useGuided gives the commands a progress of their own and the connected target disk.
func useGuided(t *testing.T) {
	t.Helper()
	oldDir, oldMarker, oldOn, oldFile, oldBoot := guidedDir, guidedMarker, guidedBackupOn, backupTargetsFile, guidedBootID
	t.Cleanup(func() {
		guidedDir, guidedMarker, guidedBackupOn, backupTargetsFile, guidedBootID = oldDir, oldMarker, oldOn, oldFile, oldBoot
	})
	list := filepath.Join(t.TempDir(), "backup.json")
	if err := os.WriteFile(list, []byte(guidedTargets), 0o600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	guidedDir = filepath.Join(root, "qhost-host", "restore-host")
	guidedMarker = filepath.Join(root, "restore-pending")
	guidedBackupOn = func() (bool, error) { return false, nil }
	guidedBootID = func() string { return "boot-1" }
	backupTargetsFile = func() string { return list }
}

// guidedStep reads the step as the interface does.
func guidedStep(t *testing.T, id guided.ID) (guided.View, guided.StepView) {
	t.Helper()
	code, stdout, stderr := run(t, "backup", "restore-host", "--output", "json")
	var v guided.View
	if err := json.Unmarshal([]byte(stdout), &v); err != nil || code != 0 {
		t.Fatalf("code %d, %v, stdout %q, stderr %q", code, err, stdout, stderr)
	}
	s, ok := v.Step(id)
	if !ok {
		t.Fatalf("no step %s in %q", id, stdout)
	}
	return v, s
}

// ran runs a command that must end well.
func ran(t *testing.T, args ...string) (stdout, stderr string) {
	t.Helper()
	code, stdout, stderr := run(t, args...)
	if code != 0 {
		t.Fatalf("%v: code %d, stderr %q", args, code, stderr)
	}
	return stdout, stderr
}

func wantGuided(t *testing.T, id guided.ID, state guided.State, next guided.ID) guided.StepView {
	t.Helper()
	v, s := guidedStep(t, id)
	if s.State != state || v.Next != next {
		t.Fatalf("%s is %s, want %s, next is %s, want %s: %+v", id, s.State, state, v.Next, next, s)
	}
	return s
}

var guidedFirewall = []string{"backup", "restore-firewall", "disk", "0123abcd", "--output", "json"}

func TestBackupRestoreHostNotesOnlyALedAndConfirmedStep(t *testing.T) {
	open := false
	useRestoreFirewall(t, &open)
	useGuided(t)
	if _, stderr := ran(t, append(guidedFirewall, "--confirm")...); strings.Contains(stderr, "guided") {
		t.Errorf("stderr %q", stderr)
	}
	if _, err := os.Lstat(guidedDir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("progress without a start: %v", err)
	}
	wantGuided(t, guided.StepFirewall, guided.Open, guided.StepSnapshot)
	if _, stderr := ran(t, "backup", "restore-host", "start", "disk", "0123abcd"); !strings.Contains(stderr, "sudo qhost backup compare disk 0123abcd") {
		t.Errorf("start: stderr %q", stderr)
	}
	ran(t, "backup", "restore-host", "done", "compare", "old-server-off")
	ran(t, "backup", "restore-host", "skip", "packages")
	// The list of the entries is no run, and the interface gets them also when none is chosen.
	run(t, guidedFirewall...)
	stdout, _ := ran(t, append(guidedFirewall, "--list", "--skip", "443/tcp", "--skip", "8080/tcp")...)
	if entries, err := hostrestore.ParseEntries([]byte(stdout)); err != nil || len(entries) == 0 || entries[0].State == "" || len(hostrestore.Chosen(entries)) != 0 {
		t.Errorf("%+v, %v", entries, err)
	}
	if code, _, _ := run(t, append(guidedFirewall, "--list", "--confirm")...); code != 2 {
		t.Errorf("--list with --confirm: code %d", code)
	}
	wantGuided(t, guided.StepFirewall, guided.Open, guided.StepRecipes)
}

func TestBackupRestoreHostLeadsThroughAStepWithADeadline(t *testing.T) {
	open := false
	f := useRestoreFirewall(t, &open)
	useGuided(t)
	useControllingTerminal(t, true)
	ran(t, "backup", "restore-host", "start", "disk", "0123abcd")
	_, stderr := ran(t, append(guidedFirewall, "--skip", "8080/tcp", "--confirm")...)
	s := wantGuided(t, guided.StepFirewall, guided.Waiting, guided.StepFirewall)
	if s.RevertAt.IsZero() || !strings.Contains(stderr, s.Entry) || !slices.Equal(s.Choice.Skip, []string{"8080/tcp"}) || s.Counts.Applied != 1 || s.Counts.Missed != 0 {
		t.Errorf("step %+v, stderr %q", s, stderr)
	}
	stdout, stderr := ran(t, "backup", "restore-host")
	if !strings.Contains(stdout, "confirm it from a new login until") || !strings.Contains(stderr, "sudo qhost host confirm "+s.Entry) {
		t.Errorf("stdout %q, stderr %q", stdout, stderr)
	}
	// A new login confirms it with the command that was there before, and the restore knows.
	changeEnv.loginStart = func() (time.Time, error) { return changeEnv.now().Add(time.Minute), nil }
	ran(t, "host", "confirm", s.Entry)
	wantGuided(t, guided.StepFirewall, guided.Done, guided.StepCompare)
	// Nothing left to do ends the step as well.
	open, f.w.calls = true, nil
	ran(t, append(guidedFirewall, "--confirm")...)
	if s := wantGuided(t, guided.StepFirewall, guided.Done, guided.StepCompare); s.Counts.Present == 0 || len(f.w.calls) != 0 {
		t.Errorf("after the second run: %+v, ran %v", s, f.w.calls)
	}
}

func TestBackupRestoreHostKeepsAFailureWithoutTheSecret(t *testing.T) {
	useHostFixture(t, 0)
	useGuided(t)
	old := restoreQhost
	t.Cleanup(func() { restoreQhost = old })
	readErr := error(nil)
	restoreQhost = func(context.Context, string, string) ([]hostchange.RestoreCheck, error) {
		return []hostchange.RestoreCheck{{ID: hostchange.RestoreQhostVault, Kind: "vault"}}, readErr
	}
	pass := inventedPassphrase()
	useRestoreAction(t, hostchange.ActionBackupRestoreQhost, true)
	run(t, "backup", "restore-host", "start", "disk", "0123abcd")
	useVaultTerminal(t, true, pass)
	command := []string{"backup", "restore-qhost", "disk", "0123abcd", "--confirm"}
	if code, _, _ := run(t, command...); code == 0 {
		t.Fatal("the action did not fail")
	}
	_, s := guidedStep(t, guided.StepQhost)
	data, err := os.ReadFile(filepath.Join(guidedDir, "progress.json"))
	if err != nil || s.State != guided.Failed || s.Error == "" || strings.Contains(string(data), pass) || strings.Contains(string(data), "recovery_key") {
		t.Errorf("%v, step %+v, file %s", err, s, data)
	}
	readErr = errors.New("the repository does not answer")
	if code, _, _ := run(t, command...); code == 0 {
		t.Error("the step ran without a snapshot")
	}
	if v, s := guidedStep(t, guided.StepQhost); s.Error != readErr.Error() || v.Next != guided.StepCompare {
		t.Errorf("%+v, next %s", s, v.Next)
	}
}

func TestBackupRestoreHostNamesADamagedProgressAndDiscardsIt(t *testing.T) {
	open := false
	useRestoreFirewall(t, &open)
	useGuided(t)
	run(t, "backup", "restore-host", "start", "disk", "0123abcd")
	file := filepath.Join(guidedDir, "progress.json")
	if err := os.WriteFile(file, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := run(t, "backup", "restore-host"); code == 0 || stdout != "" || !strings.Contains(stderr, file) || !strings.Contains(stderr, "config-invalid") ||
		!strings.Contains(stderr, "restore-host discard --confirm") {
		t.Errorf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	// The step itself does not depend on the progress.
	if code, _, stderr := run(t, "backup", "restore-firewall", "disk", "0123abcd", "--confirm"); code != 0 || !strings.Contains(stderr, "did not note this step") {
		t.Errorf("code %d, stderr %q", code, stderr)
	}
	if code, _, _ := run(t, "backup", "restore-host", "discard"); code != 2 {
		t.Errorf("discard without --confirm: code %d", code)
	}
	if _, err := os.Lstat(file); err != nil {
		t.Error(err)
	}
	if code, _, stderr := run(t, "backup", "restore-host", "discard", "--confirm"); code != 0 {
		t.Errorf("code %d, stderr %q", code, stderr)
	}
	if v, _ := guidedStep(t, guided.StepSnapshot); v.Next != guided.StepSnapshot {
		t.Errorf("next is %s", v.Next)
	}
}

func TestBackupRestoreHostNeedsRootAndAKnownStep(t *testing.T) {
	useHostFixture(t, 0)
	useGuided(t)
	for _, args := range [][]string{{"skip", "packages"}, {"start", "usb", "0123abcd"}, {"start", "disk", "latest"}, {"done", "unknown"}} {
		if code, stdout, _ := run(t, append([]string{"backup", "restore-host"}, args...)...); code == 0 || stdout != "" {
			t.Errorf("%v: code %d, stdout %q", args, code, stdout)
		}
	}
	for _, f := range []string{"toon", "compact", "table"} {
		if code, stdout, stderr := run(t, "backup", "restore-host", "--output", f); code != 0 || !strings.Contains(stdout, "restore") && !strings.Contains(stdout, "packages") {
			t.Errorf("%s: code %d, stdout %q, stderr %q", f, code, stdout, stderr)
		}
	}
	hostEnv.euid = func() int { return 1000 }
	for _, args := range [][]string{nil, {"start", "disk", "0123abcd"}, {"discard", "--confirm"}} {
		if code, stdout, _ := run(t, append([]string{"backup", "restore-host"}, args...)...); code == 0 || stdout != "" {
			t.Errorf("without root %v: code %d, stdout %q", args, code, stdout)
		}
	}
}

func TestBackupRestoreHostKeepsTheChoiceInThePlan(t *testing.T) {
	open := false
	useRestoreFirewall(t, &open)
	useGuided(t)
	ran(t, "backup", "restore-host", "start", "disk", "0123abcd")
	ran(t, "backup", "restore-host", "done", "compare", "--skip", "cron", "--add", "hostname")
	if s := wantGuided(t, guided.StepCompare, guided.Done, guided.StepOldOff); !slices.Equal(s.Choice.Skip, []string{"cron"}) || !slices.Equal(s.Choice.Add, []string{"hostname"}) {
		t.Errorf("choice %+v", s.Choice)
	}
	for _, args := range [][]string{{"compare", "--skip", "nothing"}, {"doctor", "--skip", "cron"}, {"compare", "doctor", "--add", "cron"}} {
		if code, _, _ := run(t, append([]string{"backup", "restore-host", "done"}, args...)...); code != 2 {
			t.Errorf("%v: code %d", args, code)
		}
	}
}

// The way in the help is the one the steps take.
func TestTheHelpOfRestoreHostNamesEveryStepInItsOrder(t *testing.T) {
	for name, text := range map[string]string{"long": backupGuidedLong, "short": backupShortHelp["backup restore-host"]} {
		at := 0
		for _, s := range guided.Steps {
			i := strings.Index(text[at:], ". "+string(s.ID))
			if i < 0 {
				t.Errorf("%s: %s is missing or out of order", name, s.ID)
				continue
			}
			at += i
			if name == "long" && s.Command != "" && !strings.HasPrefix(text[at:], ". "+string(s.ID)+": sudo qhost backup "+s.Command+" ") {
				t.Errorf("%s has another command", s.ID)
			}
		}
	}
}
