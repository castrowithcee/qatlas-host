package cli

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// useRestoreSSH gives the command a snapshot and a demo of the action. The keys are here already once done is set.
func useRestoreSSH(t *testing.T, done *bool) *changeFixture {
	t.Helper()
	f := newChangeFixture(t, 0)
	changeEnv.unitDir = t.TempDir()
	if err := changeEnv.registry().Register(hostchange.Definition{ID: hostchange.ActionBackupRestoreSSH,
		Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "Take the demo SSH over.", RevertAfter: hostchange.RestoreSSHRevertAfter,
				Commands: []hostchange.Command{{Argv: []string{"demo-set", strings.Join(args[2:], ","), "alpha"}}}}, nil
		},
		Inverse: func(json.RawMessage) (hostchange.Plan, error) { return hostchange.Plan{Sentence: "Put it back."}, nil }}); err != nil {
		t.Fatal(err)
	}
	old := restoreSSH
	t.Cleanup(func() { restoreSSH = old })
	restoreSSH = func(context.Context, string, string) ([]hostchange.RestoreCheck, error) {
		return []hostchange.RestoreCheck{
			{ID: hostchange.RestoreSSHKeys, Name: "SSH keys of the server", Present: *done, Notes: []string{"only when the old server is off"}},
			{ID: "setting:X11Forwarding", Name: "X11Forwarding yes", Off: true, Notes: []string{"it opens more"}},
			{ID: "setting:AllowUsers", Name: "AllowUsers demo\x1b[2J", Problem: "it decides who gets in"},
		}, nil
	}
	return f
}

var restoreSSHArgs = []string{"backup", "restore-ssh", "disk", "0123abcd", "--output", "json"}

func TestBackupRestoreSSHPreviewNamesNotesAndTheDeadline(t *testing.T) {
	done := false
	f := useRestoreSSH(t, &done)
	code, stdout, stderr := run(t, restoreSSHArgs...)
	for _, want := range []string{"only when the old server is off", "add it with --add setting:X11Forwarding", "it decides who gets in"} {
		if code != 2 || !strings.Contains(stdout, want) || strings.Contains(stdout, `\u001b`) {
			t.Errorf("code %d, stdout lacks %q: %q", code, want, stdout)
		}
	}
	if !strings.Contains(stderr, "within 10m0s") || len(f.w.calls) != 0 {
		t.Errorf("preview: stderr %q, ran %v", stderr, f.w.calls)
	}
}

func TestBackupRestoreSSHTakesOnlyWhatMayCome(t *testing.T) {
	done := false
	f := useRestoreSSH(t, &done)
	args := slices.Clip(restoreSSHArgs)
	if code, _, _ := run(t, append(args, "--add", "setting:AllowUsers", "--confirm")...); code == 0 || len(f.w.calls) != 0 {
		t.Errorf("a setting that never comes: code %d, ran %v", code, f.w.calls)
	}
	code, stdout, stderr := run(t, append(args, "--confirm")...)
	if code != 0 || len(f.w.calls) == 0 || f.w.calls[0] != "demo-set host-keys alpha" ||
		!strings.Contains(stdout, hostchange.RestoreApplied) || !strings.Contains(stderr, "sudo qhost host confirm ") {
		t.Errorf("code %d, ran %v, stdout %q, stderr %q", code, f.w.calls, stdout, stderr)
	}
	done, f.w.calls = true, nil
	if code, stdout, stderr = run(t, append(args, "--confirm")...); code != 0 || len(f.w.calls) != 0 || !strings.Contains(stdout, hostchange.RestorePresent) {
		t.Errorf("second run: code %d, ran %v, stdout %q, stderr %q", code, f.w.calls, stdout, stderr)
	}
}
