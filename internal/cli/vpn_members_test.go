package cli

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// vpnDemoKey is an invented public key made at run time.
func vpnDemoKey(c string) string {
	return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(c, 32)))
}

func hubState() string {
	return `{"format":1,"hub":{"interface":"qhost0","dns_name":"vpn.example.org","network":"10.99.0.0/24","address":"10.99.0.1","port":51820,` +
		`"public_key":"` + vpnDemoKey("h") + `"},"invites":[{"id":"0123456789abcdef","name":"web-2","address":"10.99.0.3","expires":"2099-01-01T00:00:00Z"}],` +
		`"members":[{"name":"web-1","address":"10.99.0.2","public_key":"` + vpnDemoKey("m") + `","joined":"2030-01-01T00:00:00Z"}]}`
}

func TestVPNMembersInviteShowsTheInvitation(t *testing.T) {
	f := useVPNFixture(t, true, hubState())
	if code, _, errOut := run(t, "vpn", "members", "invite", "web-2"); code != 2 || !strings.Contains(errOut, "vpn.member-invite web-2") || len(f.w.calls) != 0 {
		t.Fatalf("preview: %d %q", code, errOut)
	}
	code, out, _ := run(t, "vpn", "members", "invite", "web-2", "--confirm", "--output", "json")
	m := decode(t, out)
	want := "qhost-vpn-invitation-v1:0123456789abcdef:vpn.example.org:51820:" + vpnDemoKey("h") + ":10.99.0.3/24:20990101000000Z"
	if code != 0 || m["invitation"] != want || m["address"] != "10.99.0.3" {
		t.Fatalf("code %d, out %q", code, out)
	}
	if code, _, errOut := run(t, "vpn", "members", "invite", "Web 2", "--confirm"); code == 0 || !strings.Contains(errOut, "not a name") {
		t.Fatalf("bad name: %d %q", code, errOut)
	}
}

func TestVPNMembersAcceptAndRemoveRunTheirActions(t *testing.T) {
	f := useVPNFixture(t, true, hubState())
	ans := "qhost-vpn-answer-v1:0123456789abcdef:" + vpnDemoKey("n")
	if code, _, _ := run(t, "vpn", "members", "accept", ans, "--confirm"); code != 0 {
		t.Fatalf("accept: %d", code)
	}
	if code, _, _ := run(t, "vpn", "members", "remove", "web-1", "--confirm"); code != 0 {
		t.Fatalf("remove: %d", code)
	}
	if got := strings.Join(f.w.calls, ","); got != "demo-vpn.member-add,demo-vpn.member-remove" {
		t.Fatalf("ran %s", got)
	}
}

func TestVPNMembersList(t *testing.T) {
	useVPNFixture(t, true, hubState())
	code, out, _ := run(t, "vpn", "members", "list", "--output", "json")
	if code != 0 || !strings.Contains(out, `"last_contact":"needs-root"`) || !strings.Contains(out, `"kind":"invitation"`) {
		t.Fatalf("code %d, out %s", code, out)
	}
	vpnEnv.handshakes = func(context.Context) map[string]int64 { return map[string]int64{vpnDemoKey("m"): 1893456000} }
	if _, out, _ = run(t, "vpn", "members", "list", "--output", "json"); !strings.Contains(out, `"last_contact":"2030-01-01T00:00:00Z"`) {
		t.Fatalf("out %s", out)
	}
	useVPNFixture(t, true, "")
	if code, _, _ := run(t, "vpn", "members", "list"); code == 0 {
		t.Error("a list without a hub")
	}
}

func TestVPNJoinInstallsWireGuardFirstAndShowsTheAnswer(t *testing.T) {
	inv := "qhost-vpn-invitation-v1:0123456789abcdef:vpn.example.org:51820:" + vpnDemoKey("h") + ":10.99.0.3/24:20990101000000Z"
	member := `{"format":1,"membership":{"interface":"qhost0","invite":"0123456789abcdef","hub_dns_name":"vpn.example.org","hub_port":51820,` +
		`"hub_public_key":"` + vpnDemoKey("h") + `","address":"10.99.0.3/24","public_key":"` + vpnDemoKey("n") + `"}}`
	f := useVPNFixture(t, false, member)
	if code, _, errOut := run(t, "vpn", "join", inv+"\n[Peer]", "--confirm"); code == 0 || len(f.w.calls) != 0 {
		t.Fatalf("a bad invitation: %d %q", code, errOut)
	}
	code, out, _ := run(t, "vpn", "join", inv, "--confirm", "--output", "json")
	want := vpnhub.Answer{ID: "0123456789abcdef", Key: vpnDemoKey("n")}.String()
	if code != 0 || strings.Join(f.w.calls, ",") != "demo-recipe.install,demo-vpn.join" || !strings.Contains(out, `"answer":"`+want+`"`) {
		t.Fatalf("code %d, ran %v, out %s", code, f.w.calls, out)
	}
	code, out, _ = run(t, "vpn", "answer", "--output", "json")
	if code != 0 || decode(t, out)["answer"] != want || decode(t, out)["hub"] != "vpn.example.org:51820" {
		t.Fatalf("answer: %d %s", code, out)
	}
	useVPNFixture(t, true, "")
	if code, _, errOut := run(t, "vpn", "answer"); code == 0 || !strings.Contains(errOut, "not joined") {
		t.Fatalf("answer without membership: %d %q", code, errOut)
	}
}
