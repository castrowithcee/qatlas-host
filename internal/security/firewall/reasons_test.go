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
