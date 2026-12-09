package firewall

import (
	"encoding/hex"
	"testing"
	"testing/fstest"
)

func comment(s string) string { return " comment=" + hex.EncodeToString([]byte(s)) }

func TestReportShowsTheReasonOfAPort(t *testing.T) {
	f := ufwHost(true)
	f.files["etc/ufw/user.rules"] = &fstest.MapFile{Data: []byte("### tuple ### allow tcp 80 0.0.0.0/0 any 0.0.0.0/0 in" + comment("demo web") + "\n")}
	r := Read(t.Context(), f.env(), nil)
	if p := find(t, r, "tcp", "0.0.0.0", 80); p.Reason != "demo web" {
		t.Errorf("reason %q", p.Reason)
	}
	if p := find(t, r, "tcp", "0.0.0.0", 22); p.Reason != "" {
		t.Errorf("a port without comment has no reason: %q", p.Reason)
	}
	// Without root the rule files cannot be read: no reason, and no failure.
	f = ufwHost(false)
	f.files["etc/ufw/user.rules"] = &fstest.MapFile{Data: []byte("### tuple ### allow tcp 80 0.0.0.0/0 any 0.0.0.0/0 in" + comment("demo web") + "\n")}
	if p := find(t, Read(t.Context(), f.env(), nil), "tcp", "0.0.0.0", 80); p.Reason != "" {
		t.Errorf("reason without root: %q", p.Reason)
	}
}

func TestReportListsAnOpenPortNothingListensOn(t *testing.T) {
	f := ufwHost(true)
	f.files["etc/ufw/user.rules"] = &fstest.MapFile{Data: []byte(
		"### tuple ### allow tcp 8123 0.0.0.0/0 any 0.0.0.0/0 in" + comment("demo cache, not running yet") + "\n" +
			"### tuple ### allow tcp 80 0.0.0.0/0 any 0.0.0.0/0 in" + comment("demo web") + "\n" +
			"### tuple ### allow tcp 9000:9010 0.0.0.0/0 any 0.0.0.0/0 in" + comment("demo range") + "\n" +
			"### tuple ### allow tcp 5432 0.0.0.0/0 any 192.0.2.7 in" + comment("demo db") + "\n")}
	r := Read(t.Context(), f.env(), nil)
	p := find(t, r, "tcp", "any", 8123)
	if p.Origin != OriginFirewall || p.Reach != ReachOpen || p.Reason != "demo cache, not running yet" {
		t.Errorf("open-only port %+v", p)
	}
	n := 0
	for _, q := range r.Ports {
		if q.Origin == OriginFirewall {
			n++
		}
	}
	// Port 80 is listed once more only if nothing listens on it; ranges and rules for some senders are left out.
	if n < 1 || n > 2 {
		t.Errorf("%d open-only ports in %+v", n, r.Ports)
	}
	// Without root the rules are unknown, so no such port.
	f = ufwHost(false)
	f.files["etc/ufw/user.rules"] = &fstest.MapFile{Data: []byte("### tuple ### allow tcp 8123 0.0.0.0/0 any 0.0.0.0/0 in" + comment("x") + "\n")}
	for _, q := range Read(t.Context(), f.env(), nil).Ports {
		if q.Origin == OriginFirewall {
			t.Errorf("open-only port without root: %+v", q)
		}
	}
}

func TestReportShowsTheKeptReasonOfAForeignFirewall(t *testing.T) {
	kept := `{"format": 1, "reasons": [{"port": 80, "protocol": "tcp", "reason": "demo web"}]}`
	for name, tc := range map[string]struct{ root, want bool }{"without root": {false, true}, "with root": {true, true}} {
		f := pleskHost(tc.root)
		f.files["etc/qhost/port-reasons.json"] = &fstest.MapFile{Data: []byte(kept)}
		r := Read(t.Context(), f.env(), nil)
		if r.Control != ControlForeign {
			t.Fatalf("%s: control %v", name, r.Control)
		}
		if p := find(t, r, "tcp", "0.0.0.0", 80); p.Reason != "demo web" {
			t.Errorf("%s: reason %q", name, p.Reason)
		}
		if p := find(t, r, "tcp", "0.0.0.0", 22); p.Reason != "" {
			t.Errorf("%s: a port without an entry has no reason: %q", name, p.Reason)
		}
	}
	// A damaged file, a file of another format and a missing file give no reason and no failure.
	for _, data := range []string{`{`, `{"format": 99, "reasons": []}`, ""} {
		f := pleskHost(false)
		if data != "" {
			f.files["etc/qhost/port-reasons.json"] = &fstest.MapFile{Data: []byte(data)}
		}
		if p := find(t, Read(t.Context(), f.env(), nil), "tcp", "0.0.0.0", 80); p.Reason != "" {
			t.Errorf("reason %q from %q", p.Reason, data)
		}
	}
	// ufw takes the reason from the comment of the rule only.
	f := ufwHost(true)
	f.files["etc/qhost/port-reasons.json"] = &fstest.MapFile{Data: []byte(kept)}
	if p := find(t, Read(t.Context(), f.env(), nil), "tcp", "0.0.0.0", 80); p.Reason != "" {
		t.Errorf("ufw used the file: %q", p.Reason)
	}
}

func pleskHost(root bool) *fake {
	f := ufwHost(root)
	f.files["usr/local/psa/version"] = &fstest.MapFile{Data: []byte("18.0\n")}
	f.files["opt/psa/var/modules/firewall/firewall-active.sh"] = &fstest.MapFile{}
	return f
}
