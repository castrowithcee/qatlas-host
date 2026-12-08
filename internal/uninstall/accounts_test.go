package uninstall

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestUninstallEndsTheSessionsOfTheControlStationsBeforeTheirAccount(t *testing.T) {
	f, _, _ := newHost(t)
	plan, err := f.host().Plan(false, testPages, nil)
	if err != nil {
		t.Fatal(err)
	}
	cmds := plan.Commands()
	end := slices.IndexFunc(cmds, func(c string) bool { return strings.HasPrefix(c, "loginctl terminate-user qhost-control,") })
	if end < 0 || end+1 >= len(cmds) || cmds[end+1] != "userdel qhost-control" {
		t.Fatalf("commands = %q", cmds)
	}
	if !strings.Contains(plan.Sentence(), "open sessions of the control stations are ended") {
		t.Errorf("the sentence does not name the sessions: %q", plan.Sentence())
	}
}

func TestUninstallKeepsTheControlStationAccountWhileItsProcessesRun(t *testing.T) {
	f, _, _ := newHost(t)
	wait := stationEndWait
	stationEndWait = 50 * time.Millisecond
	t.Cleanup(func() { stationEndWait = wait })
	status := filepath.Join(f.root, "proc", "4242", "status")
	if err := os.MkdirAll(filepath.Dir(status), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(status, []byte("Name:\tsystemd\nUid:\t994\t994\t994\t994\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := f.host().Plan(false, testPages, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := plan.Apply(context.Background()); err == nil || !strings.Contains(err.Error(), "PID 4242") {
		t.Fatalf("apply = %v", err)
	}
	if slices.Contains(f.ran, "userdel qhost-control") || !slices.Contains(f.ran, "loginctl terminate-user qhost-control") {
		t.Errorf("ran %q", f.ran)
	}
	if !strings.Contains(f.passwd(t), "qhost-control") {
		t.Error("the account was deleted while its process ran")
	}
}
