package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func TestTheProtocolAndTheHostAgreeOnTheNameOfATarget(t *testing.T) {
	for _, name := range []string{"disk", "a", "a-1", "1a", "-a", "", "A", "a_b", "../x", strings.Repeat("a", 32), strings.Repeat("a", 33)} {
		if control.ValidBackupTarget(name) != backuptarget.ValidName(name) {
			t.Errorf("%q: the protocol says %v", name, control.ValidBackupTarget(name))
		}
	}
}

func TestControlBackupKeysIsForAPersonAsRoot(t *testing.T) {
	useHostFixture(t, 1000)
	svc := startFakeHostService(t, fakeHandlers{control.ControlBackupKeysCommand: func(json.RawMessage) any { return control.ControlBackupKeysResult{} }})
	if code, _, stderr := run(t, "control", "backup-keys"); code == 0 || !strings.Contains(stderr, "sudo") {
		t.Fatalf("without root: code %d, stderr %q", code, stderr)
	}
	asRoot(t)
	if code, _, stderr := run(t, "control", "backup-keys", "--agent"); code == 0 || !strings.Contains(stderr, "not to an agent") {
		t.Fatalf("an agent: code %d, stderr %q", code, stderr)
	}
	if svc.count(control.ControlBackupKeysCommand) != 0 {
		t.Fatal("the host service was asked")
	}
	if code, _, stderr := run(t, "control", "backup-keys"); code != 0 || !strings.Contains(stderr, "keeps no backup key") {
		t.Fatalf("none kept: code %d, stderr %q", code, stderr)
	}
	if code, _, stderr := run(t, "control", "backup-keys", "--host", "198.51.100.9"); code == 0 || !strings.Contains(stderr, "198.51.100.9") {
		t.Fatalf("an unknown host: code %d, stderr %q", code, stderr)
	}
}

func TestControlBackupKeysShowsTheKeys(t *testing.T) {
	useHostFixture(t, 0)
	key, err := backuptarget.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2030, 3, 4, 5, 6, 7, 0, time.UTC)
	startFakeHostService(t, fakeHandlers{control.ControlBackupKeysCommand: func(json.RawMessage) any {
		return control.ControlBackupKeysResult{More: true, Keys: []control.ControlBackupKey{
			{Host: "198.51.100.7", Fingerprint: "SHA256:demo", Target: "disk", KeptAt: at, Key: key}, {Host: "198.51.100.8", Target: "nas", KeptAt: at, Coupled: true}}}
	}})
	code, stdout, stderr := run(t, "control", "backup-keys", "--output", "json")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(stdout), &rows); code != 0 || err != nil || len(rows) != 2 {
		t.Fatalf("code %d, stderr %q, %v", code, stderr, err)
	}
	for field, want := range map[string]any{"key": key, "host": "198.51.100.7", "target": "disk", "coupled": false, "kept_at": "2030-03-04T05:06:07Z"} {
		if rows[0][field] != want {
			t.Errorf("%s = %v, want %v", field, rows[0][field], want)
		}
	}
	if strings.Contains(stderr, key) || !strings.Contains(stderr, "1 of the kept keys cannot be read") || !strings.Contains(stderr, "--host") {
		t.Errorf("stderr %q", stderr)
	}
}

func TestBackupTargetKeepKeysRunsItsActionForAPerson(t *testing.T) {
	f := newChangeFixture(t, 0)
	if err := changeEnv.registry().Register(hostchange.Definition{ID: hostchange.ActionBackupKeepKeys, Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
		return hostchange.Plan{Sentence: "Keep the keys.", NotReversible: "demo", Notice: func() string { return "one key is open" },
			Commands: []hostchange.Command{{Argv: append([]string{"demo-keep"}, args...)}}}, nil
	}}); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := run(t, "backup", "target", "keep-keys", "--confirm", "--agent"); code == 0 || !strings.Contains(stderr, "not for an agent") || len(f.w.calls) != 0 {
		t.Fatalf("an agent: code %d, stderr %q", code, stderr)
	}
	code, stdout, stderr := run(t, "backup", "target", "keep-keys", "--confirm", "--output", "json")
	if code != 0 || len(f.w.calls) != 1 || f.w.calls[0] != "demo-keep" || !strings.Contains(stdout, `"one key is open"`) || !strings.Contains(stderr, "warning: one key is open") {
		t.Fatalf("code %d, ran %v, stderr %q", code, f.w.calls, stderr)
	}
}
