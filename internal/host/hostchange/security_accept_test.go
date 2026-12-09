package hostchange

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/hostsecurity"
)

func newSecurityFixture(t *testing.T) (*fwWorld, *Runner) {
	t.Helper()
	w, r := newFirewallFixture(t, "ufw")
	if err := os.MkdirAll(w.path("etc/qhost"), 0o750); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2030, 5, 6, 7, 8, 9, 0, time.UTC)
	if err := RegisterSecurityActions(r.Registry, SecurityHost{Root: w.root, Now: func() time.Time { return at }}); err != nil {
		t.Fatal(err)
	}
	return w, r
}

func (w *fwWorld) accepted(t *testing.T) []hostsecurity.Accepted {
	t.Helper()
	got, ok, err := hostsecurity.Read(os.DirFS(w.root))
	if err != nil || !ok {
		t.Fatalf("security file: ok=%v err=%v", ok, err)
	}
	return got
}

func TestSecurityAcceptWritesTheFileWithFormatNumberAndTime(t *testing.T) {
	w, r := newSecurityFixture(t)
	res, err := r.Apply(t.Context(), ActionSecurityAccept, []string{"ssh.password", "demo host is only reachable over the VPN"}, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if _, err := r.Apply(t.Context(), ActionSecurityAccept, []string{"admin:demo-user", "the demo owner"}, nil); err != nil {
		t.Fatal(err)
	}
	// A second acceptance of the same finding replaces the reason.
	if _, err := r.Apply(t.Context(), ActionSecurityAccept, []string{"ssh.password", "VPN only"}, nil); err != nil {
		t.Fatal(err)
	}
	got := w.accepted(t)
	if len(got) != 2 || got[0].ID != "admin:demo-user" || got[1].Reason != "VPN only" || !got[1].Time.Equal(time.Date(2030, 5, 6, 7, 8, 9, 0, time.UTC)) {
		t.Errorf("accepted %+v", got)
	}
	data, _ := os.ReadFile(w.path(hostsecurity.File))
	if !strings.Contains(string(data), `"format": 1`) {
		t.Errorf("no format number:\n%s", data)
	}
	for _, c := range w.calls {
		if !strings.HasPrefix(c, "[builtin] file-write ") {
			t.Errorf("only the file may be written, ran %q", c)
		}
	}
}

func TestSecurityAcceptRefusesBadInput(t *testing.T) {
	_, r := newSecurityFixture(t)
	for name, args := range map[string][]string{
		"no reason": {"ssh.password", " "}, "dash": {"ssh.password", "--x"}, "line break": {"ssh.password", "a\nb"},
		"too long": {"ssh.password", strings.Repeat("x", MaxFirewallReason+1)}, "bad id": {"SSH Password", "demo"},
		"empty id": {"", "demo"}, "missing": {"ssh.password"},
	} {
		var ae *ArgumentError
		if _, err := r.Apply(t.Context(), ActionSecurityAccept, args, nil); !errors.As(err, &ae) {
			t.Errorf("%s: got %v, want an argument error", name, err)
		}
	}
}

func TestSecurityAcceptRefusesAForeignFormatAndAMissingFolder(t *testing.T) {
	w, r := newSecurityFixture(t)
	path := w.path(hostsecurity.File)
	if err := os.WriteFile(path, []byte(`{"format": 99, "accepted": []}`), 0o640); err != nil {
		t.Fatal(err)
	}
	var ref *RefusedError
	if _, err := r.Apply(t.Context(), ActionSecurityAccept, []string{"ssh.password", "demo"}, nil); !errors.As(err, &ref) {
		t.Fatalf("got %v, want a refusal", err)
	}
	if _, _, err := hostsecurity.Read(os.DirFS(w.root)); !errors.Is(err, formatnum.ErrFormat) {
		t.Errorf("read: %v, want a format refusal", err)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), "99") {
		t.Errorf("the file was overwritten: %s", data)
	}
	if err := os.Remove(path); err != nil || os.Remove(w.path("etc/qhost")) != nil {
		t.Fatal(err)
	}
	if _, err := r.Apply(t.Context(), ActionSecurityAccept, []string{"ssh.password", "demo"}, nil); !errors.As(err, &ref) {
		t.Fatalf("got %v, want a refusal for the missing folder", err)
	}
}

func TestSecurityUnacceptAndUndoRestoreTheFileExactly(t *testing.T) {
	w, r := newSecurityFixture(t)
	if _, err := r.Apply(t.Context(), ActionSecurityAccept, []string{"ssh.password", "demo"}, nil); err != nil {
		t.Fatal(err)
	}
	var ref *RefusedError
	if _, err := r.Apply(t.Context(), ActionSecurityUnaccept, []string{"updates.auto"}, nil); !errors.As(err, &ref) {
		t.Fatalf("got %v, want a refusal: nothing to take back", err)
	}
	before, _ := os.ReadFile(w.path(hostsecurity.File))
	res, err := r.Apply(t.Context(), ActionSecurityUnaccept, []string{"ssh.password"}, nil)
	if err != nil || len(w.accepted(t)) != 0 {
		t.Fatalf("%v %+v", err, w.accepted(t))
	}
	if u, err := r.Undo(t.Context(), res.Entry.ID); err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	if after, _ := os.ReadFile(w.path(hostsecurity.File)); string(after) != string(before) {
		t.Errorf("the undo did not restore the file:\n%s\nwant\n%s", after, before)
	}
}

func TestSecurityAcceptUndoOfTheFirstAcceptanceRemovesTheFile(t *testing.T) {
	w, r := newSecurityFixture(t)
	res, err := r.Apply(t.Context(), ActionSecurityAccept, []string{"ssh.password", "demo"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(w.path(hostsecurity.File)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the file the change created is still there: %v", err)
	}
}

func TestReadAcceptedMissingFileMeansNone(t *testing.T) {
	got, ok, err := hostsecurity.Read(os.DirFS(t.TempDir()))
	if err != nil || ok || got != nil {
		t.Errorf("got %v %v %v", got, ok, err)
	}
}
