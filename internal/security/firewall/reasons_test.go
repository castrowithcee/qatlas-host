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
