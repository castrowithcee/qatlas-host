package hostchange

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// newReasonFixture is a host with a firewall that qhost does not lead ("plesk" or "none"), or ufw.
func newReasonFixture(t *testing.T, kind string) (*fwWorld, *Runner) {
	t.Helper()
	w, r := newFirewallFixture(t, kind)
	if err := os.MkdirAll(w.path("etc/qhost"), 0o750); err != nil {
		t.Fatal(err)
	}
	if kind == "plesk" {
		for _, d := range []string{"usr/local/psa", "opt/psa/var/modules/firewall"} {
			if err := os.MkdirAll(w.path(d), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := RegisterFirewallReasonActions(r.Registry, w.host()); err != nil {
		t.Fatal(err)
	}
	return w, r
}

func (w *fwWorld) reasons(t *testing.T) []hostfirewall.PortReason {
	t.Helper()
	got, ok, err := hostfirewall.ReadReasons(os.DirFS(w.root))
	if err != nil || !ok {
		t.Fatalf("reasons file: ok=%v err=%v", ok, err)
	}
	return got
}

func TestFirewallReasonSetWritesTheFileWithFormatNumber(t *testing.T) {
	w, r := newReasonFixture(t, "plesk")
	res, err := r.Apply(t.Context(), ActionFirewallReasonSet, []string{"8443", "tcp", "panel of the demo host"}, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if _, err := r.Apply(t.Context(), ActionFirewallReasonSet, []string{"80", "tcp", "demo web"}, nil); err != nil {
		t.Fatal(err)
	}
	// Changing the reason of a port replaces it, the file stays sorted.
	if _, err := r.Apply(t.Context(), ActionFirewallReasonSet, []string{"8443", "tcp", "demo panel"}, nil); err != nil {
		t.Fatal(err)
	}
	got := w.reasons(t)
	if len(got) != 2 || got[0] != (hostfirewall.PortReason{Port: 80, Protocol: "tcp", Reason: "demo web"}) || got[1].Reason != "demo panel" {
		t.Errorf("reasons %+v", got)
	}
	data, _ := os.ReadFile(w.path(hostfirewall.ReasonsFile))
	if !strings.Contains(string(data), `"format": 1`) {
		t.Errorf("no format number:\n%s", data)
	}
	for _, c := range w.calls {
		if !strings.HasPrefix(c, "[builtin] file-write ") {
			t.Errorf("only the file may be written, ran %q", c)
		}
	}
}

// newUFWReasonFixture is a host with ufw that opens 8443/tcp and a range without a comment.
func newUFWReasonFixture(t *testing.T) (*fwWorld, *Runner) {
	t.Helper()
	w, r := newReasonFixture(t, "ufw")
	if err := os.MkdirAll(w.path("etc/default"), 0o755); err != nil {
		t.Fatal(err)
	}
	w.write("etc/default/ufw", "IPV6=yes\nDEFAULT_INPUT_POLICY=\"DROP\"\n")
	data, _ := os.ReadFile(w.path("etc/ufw/user.rules"))
	w.write("etc/ufw/user.rules", string(data)+"### tuple ### allow tcp 8443 0.0.0.0/0 any 0.0.0.0/0 in\n### tuple ### allow tcp 9000:9010 0.0.0.0/0 any 0.0.0.0/0 in\n")
	return w, r
}

func TestFirewallReasonUnderUfwChangesTheCommentOfAnOpenPort(t *testing.T) {
	w, r := newUFWReasonFixture(t)
	for name, args := range map[string][]string{"closed": {"8080", "tcp", "demo"}, "other protocol": {"8443", "udp", "demo"}, "range": {"9001", "tcp", "demo"}} {
		var ref *RefusedError
		if _, err := r.Apply(t.Context(), ActionFirewallReasonSet, args, nil); !errors.As(err, &ref) || len(w.calls) != 0 {
			t.Errorf("%s: %v, calls %q", name, err, w.calls)
		}
	}
	res, err := r.Apply(t.Context(), ActionFirewallReasonSet, []string{"8443", "tcp", "demo panel"}, nil)
	if err != nil || res.Entry.Result != ResultApplied || w.calls[0] != "ufw allow 8443/tcp comment 'demo panel'" {
		t.Fatalf("%v %+v, calls %q", err, res.Entry, w.calls)
	}
	want := hostfirewall.OpenPort{Port: 8443, Protocol: "tcp", Reason: "demo panel"}
	if got := w.list(t); !slices.Contains(got, want) || len(got) != 2 {
		t.Errorf("list %+v", got)
	}
	if _, err := r.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	want.Reason = ""
	if got := w.list(t); !slices.Contains(got, want) || len(got) != 2 {
		t.Errorf("list after the undo %+v", got)
	}
}

func TestFirewallReasonUnderUfwNeverOpensAPort(t *testing.T) {
	w, r := newUFWReasonFixture(t)
	// The rule holds for IPv4 only, and ufw would open the port for IPv6 with the new comment. The undo of a reason does not
	// open a port that was closed since.
	w.write("etc/ufw/user6.rules", "")
	if err := w.host().Refusal(t.Context(), ActionFirewallReasonSet, "8443", "tcp", "demo"); err == nil || !strings.Contains(err.Error(), "IPv6") {
		t.Errorf("a rule for IPv4 only: %v", err)
	}
	if err := os.Remove(w.path("etc/ufw/user6.rules")); err != nil {
		t.Fatal(err)
	}
	res, err := r.Apply(t.Context(), ActionFirewallReasonSet, []string{"8443", "tcp", "demo panel"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Apply(t.Context(), ActionFirewallClose, []string{"8443", "tcp"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Undo(t.Context(), res.Entry.ID); err == nil || len(w.list(t)) != 1 {
		t.Errorf("the undo: %v, list %+v", err, w.list(t))
	}
}

func TestFirewallReasonRefusesBadInput(t *testing.T) {
	_, r := newReasonFixture(t, "plesk")
	for name, args := range map[string][]string{
		"no reason": {"8443", "tcp", " "}, "dash": {"8443", "tcp", "--x"}, "line break": {"8443", "tcp", "a\nb"},
		"too long": {"8443", "tcp", strings.Repeat("x", MaxFirewallReason+1)}, "bad port": {"0", "tcp", "demo"},
		"bad protocol": {"8443", "icmp", "demo"}, "missing": {"8443", "tcp"},
	} {
		var ae *ArgumentError
		if _, err := r.Apply(t.Context(), ActionFirewallReasonSet, args, nil); !errors.As(err, &ae) {
			t.Errorf("%s: got %v, want an argument error", name, err)
		}
	}
}

func TestFirewallReasonRefusesAForeignFormatAndAMissingFolder(t *testing.T) {
	w, r := newReasonFixture(t, "plesk")
	path := w.path(hostfirewall.ReasonsFile)
	if err := os.WriteFile(path, []byte(`{"format": 99, "reasons": []}`), 0o640); err != nil {
		t.Fatal(err)
	}
	var ref *RefusedError
	if _, err := r.Apply(t.Context(), ActionFirewallReasonSet, []string{"8443", "tcp", "demo"}, nil); !errors.As(err, &ref) || !errors.Is(formatnum.CheckJSON(path, "format", []byte(`{"format": 99}`), 1), formatnum.ErrFormat) {
		t.Fatalf("got %v, want a refusal", err)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), "99") {
		t.Errorf("the file was overwritten: %s", data)
	}
	if err := os.Remove(path); err != nil || os.Remove(w.path("etc/qhost")) != nil {
		t.Fatal(err)
	}
	if _, err := r.Apply(t.Context(), ActionFirewallReasonSet, []string{"8443", "tcp", "demo"}, nil); !errors.As(err, &ref) {
		t.Fatalf("got %v, want a refusal for the missing folder", err)
	}
}

func TestFirewallReasonRemoveAndUndo(t *testing.T) {
	w, r := newReasonFixture(t, "plesk")
	if _, err := r.Apply(t.Context(), ActionFirewallReasonSet, []string{"8443", "tcp", "demo panel"}, nil); err != nil {
		t.Fatal(err)
	}
	var ref *RefusedError
	if _, err := r.Apply(t.Context(), ActionFirewallReasonRemove, []string{"9999", "tcp"}, nil); !errors.As(err, &ref) {
		t.Fatalf("got %v, want a refusal: nothing to remove", err)
	}
	before, _ := os.ReadFile(w.path(hostfirewall.ReasonsFile))
	res, err := r.Apply(t.Context(), ActionFirewallReasonRemove, []string{"8443", "tcp"}, nil)
	if err != nil || len(w.reasons(t)) != 0 {
		t.Fatalf("%v %+v", err, w.reasons(t))
	}
	if u, err := r.Undo(t.Context(), res.Entry.ID); err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	if after, _ := os.ReadFile(w.path(hostfirewall.ReasonsFile)); string(after) != string(before) {
		t.Errorf("the undo did not restore the file:\n%s\nwant\n%s", after, before)
	}
}

func TestFirewallReasonUndoOfTheFirstReasonRemovesTheFile(t *testing.T) {
	w, r := newReasonFixture(t, "none")
	res, err := r.Apply(t.Context(), ActionFirewallReasonSet, []string{"8443", "tcp", "demo panel"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(w.path(hostfirewall.ReasonsFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the file the change created is still there: %v", err)
	}
}

func TestReadReasonsMissingFileMeansNone(t *testing.T) {
	got, ok, err := hostfirewall.ReadReasons(os.DirFS(t.TempDir()))
	if err != nil || ok || got != nil {
		t.Errorf("got %v %v %v", got, ok, err)
	}
}
