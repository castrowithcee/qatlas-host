package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// demoRelayHosts has a host that is reached over qrelay only, one with both ways whose last query went over qrelay,
// and one whose qrelay was denied after the direct way failed.
func demoRelayHosts() *fakeHosts {
	h := demoHosts()
	only := control.HostEntry{Name: "laptop (alice)", KeyType: "ssh-ed25519", Fingerprint: "SHA256:AbCdEf0123456789AbCdEf0123456789AbCdEf01234",
		StationID: "office", Role: "read", PairedAt: at(20, 8, 0), Relay: &control.Relay{Service: "ssh", Person: "alice", Machine: "laptop"},
		State: control.HostReachable, Route: control.RouteRelay}
	h.res.Hosts[0].Relay = &control.Relay{Service: "ssh", Person: "bob", Machine: "web"}
	h.res.Hosts[0].Route = control.RouteDirect
	h.res.Hosts[1].Reason, h.res.Hosts[1].Relay = control.CodeRelayDenied, &control.Relay{Service: "ssh", Person: "bob", Machine: "db"}
	h.res.Hosts[1].ReasonDetail = "no right assigned to this user"
	h.res.Hosts = append(h.res.Hosts, only)
	return h
}

func TestControlRouteShowsTheWaysAndTheReasonOfBoth(t *testing.T) {
	m := controlModel(t, i18n.English, demoRelayHosts(), 170, 60)
	contains(t, m, "WAY", "direct", "qrelay")
	send(m, "enter")
	contains(t, m, "Over qrelay", "bob/web/ssh", "Way used last", "direct")
	send(m, "esc", "down", "enter")
	contains(t, m, "Both ways failed", "qrelay does not let this control station connect", "qrelay said: no right assigned to this user",
		"usermod -aG qrelay-users qhost", "sudo systemctl restart qhost")
	send(m, "esc", "end", "enter")
	contains(t, m, "Address", "Over qrelay", "alice/laptop/ssh")
	if strings.Contains(m.render(), "Port    ") && strings.Contains(m.render(), "Port    0") {
		t.Fatalf("a host without an address shows port 0:\n%s", m.render())
	}
}

func TestControlRouteSetAsksWithTheExactCommand(t *testing.T) {
	m := controlModel(t, i18n.English, demoHosts(), 170, 40)
	send(m, seq(keys("end", "o", "down"), typed("alice"), keys("down"), typed("laptop"), keys("ctrl+s"))...)
	containsDialog(t, m, "Change the way to the host new.example.org: over qrelay as alice/laptop/ssh?",
		"$ sudo qhost control route set --output json --host=new.example.org --relay-person=alice --relay-machine=laptop --relay-service=ssh")
}

func TestControlRouteOnlyOverQrelayLeavesTheAddress(t *testing.T) {
	m := controlModel(t, i18n.English, demoHosts(), 170, 40)
	send(m, seq(keys("end", "o", "down"), typed("alice"), keys("down"), typed("laptop"), keys("down", "down", "pick:next", "ctrl+s"))...)
	containsDialog(t, m, "over qrelay only", "--relay-service=ssh --relay-only")
}

func TestControlRouteChecksTheEntries(t *testing.T) {
	m := controlModel(t, i18n.English, demoHosts(), 170, 40)
	// A name that starts with a hyphen could be read as an option: it is refused before any command.
	send(m, seq(keys("end", "o", "down"), typed("-x"), keys("down"), typed("laptop"), keys("ctrl+s"))...)
	if m.modal != nil || !strings.Contains(m.render(), "1 to 200 printable characters") {
		t.Fatalf("a name with a leading hyphen was not refused:\n%s", m.render())
	}
	// Only over qrelay needs the way over qrelay.
	send(m, "esc", "y", "o", "down", "down", "down", "down", "pick:next", "ctrl+s")
	if m.modal != nil || !strings.Contains(m.render(), "needs the way over qrelay") {
		t.Fatalf("only over qrelay without a way was accepted:\n%s", m.render())
	}
}

func TestControlRouteClearAsksAndRefusesWithoutAnAddress(t *testing.T) {
	m := controlModel(t, i18n.English, demoRelayHosts(), 170, 40)
	send(m, "o", "pick:next", "ctrl+s")
	containsDialog(t, m, "Take the way over qrelay away from the host web.example.org?", "$ sudo qhost control route clear --output json --host=web.example.org")
	send(m, "n", "end", "o", "pick:next", "ctrl+s")
	if m.modal != nil || !strings.Contains(m.render(), "no direct address") {
		t.Fatalf("clear without a direct address was accepted:\n%s", m.render())
	}
}

func TestControlRouteIsOfferedOnAHostRowOnly(t *testing.T) {
	m := controlModel(t, i18n.English, demoGroupHosts(), wideWidth, 30)
	send(m, "home")
	if strings.Contains(m.render(), "[ o way ]") {
		t.Fatalf("the way is offered on a group row:\n%s", m.render())
	}
}

func TestStationPairWithAWayOverQrelayOnly(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.report = `{"address":"","port":0,"name":"laptop (alice)","relay":"alice/laptop/ssh","id":"office","role":"read","host_key_type":"ssh-ed25519","host_key_fingerprint":"SHA256:demoDemoDemo"}`
	toStationsPage(t, m, demoStations())
	send(m, "p")
	paste(m, demoPairToken(t, testNow.Add(1<<40)))
	send(m, seq(keys("down"), typed("alice"), keys("down"), typed("laptop"), keys("down", "down", "pick:next", "ctrl+s"))...)
	screen := flat(m.render())
	for _, want := range []string{"over qrelay only, as its control station office?", "alice/laptop/ssh",
		"--stdin --output json --relay-person=alice --relay-machine=laptop --relay-service=ssh --relay-only"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the question lacks %q:\n%s", want, screen)
		}
	}
	send(m, "y")
	if screen = flat(m.render()); !strings.Contains(screen, "Paired with laptop (alice) over qrelay") {
		t.Fatalf("the result:\n%s", screen)
	}
}

func TestStationPairRefusesOnlyOverQrelayWithoutAWay(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toStationsPage(t, m, demoStations())
	send(m, "p")
	paste(m, demoPairToken(t, testNow.Add(1<<40)))
	send(m, "down", "down", "down", "down", "pick:next", "ctrl+s")
	if m.modal != nil || len(f.reqs) != 0 || !strings.Contains(m.render(), "needs the way over qrelay") {
		t.Fatalf("only over qrelay without a way was accepted:\n%s", m.render())
	}
}

func TestGoldenControlRelayList(t *testing.T) {
	goldenControl(t, "control.relay.list", goldenRows+6, demoRelayHosts)
}

func TestGoldenControlRelayHostBoth(t *testing.T) {
	goldenControl(t, "control.relay.bothfailed", 44, demoRelayHosts, "down", "enter")
}

func TestGoldenControlRouteForm(t *testing.T) {
	goldenControl(t, "control.route.form", 34, demoRelayHosts, "o")
}

func TestGoldenControlRouteAsk(t *testing.T) {
	goldenControl(t, "control.route.ask", 44, demoRelayHosts, "o", "pick:next", "ctrl+s")
}
