package controlcli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
)

func tower() *control.Relay { return &control.Relay{Service: "ssh", Person: "Ada", Machine: "tower"} }

func TestRouteSetSendsWhatItsFlagsNameAndShowsTheNewName(t *testing.T) {
	b := newFake(false, map[string]any{control.ControlRouteSetCommand: control.RouteResult{Name: "tower (Ada)", Relay: tower()}})
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--relay-person", "Ada", "--relay-machine", "tower", "--relay-only"},
			`{"host":"a","relay":{"service":"ssh","person":"Ada","machine":"tower"},"relay_only":true}`},
		{[]string{"--relay-person=Ada", "--relay-machine=tower", "--relay-service=shell"}, `{"host":"a","relay":{"service":"shell","person":"Ada","machine":"tower"}}`},
		{[]string{"--address", "host.example.org"}, `{"host":"a","address":"host.example.org","port":22}`},
		{[]string{"--address", "203.0.113.7:2222"}, `{"host":"a","address":"203.0.113.7","port":2222}`},
		{[]string{"--address", "2001:db8::7"}, `{"host":"a","address":"2001:db8::7","port":22}`},
		{[]string{"--address", "[2001:db8::7]:2222"}, `{"host":"a","address":"2001:db8::7","port":2222}`},
	} {
		code, stdout, stderr := runControl(t, b, terminalOf(), append([]string{"route", "set", "--host", "a", "--output", "json"}, c.args...)...)
		if code != 0 || b.last() != control.ControlRouteSetCommand+" "+c.want {
			t.Errorf("%v: code %d, asked %s, stderr %q", c.args, code, b.last(), stderr)
		}
		if !strings.Contains(stdout, "Ada/tower/ssh") || !strings.Contains(stderr, "tower (Ada) is reached over qrelay only") {
			t.Errorf("%v: stdout %q, stderr %q", c.args, stdout, stderr)
		}
	}
	if code, _, stderr := runControl(t, b, terminalOf(), "route", "clear", "--host", "a"); code != 0 || b.last() != control.ControlRouteClearCommand+` {"host":"a"}` {
		t.Errorf("clear: code %d, asked %s, stderr %q", code, b.last(), stderr)
	}
}

func TestAWayThatIsNotCompleteAsksNobody(t *testing.T) {
	b := newFake(false, nil)
	for _, args := range [][]string{{"route", "set", "--host", "a"}, {"route", "set", "--relay-only"}, {"route", "clear"},
		{"route", "set", "--host", "a", "--relay-person", "Ada"}, {"route", "set", "--host", "a", "--relay-service", "ssh"},
		{"route", "set", "--host", "a", "--relay-only", "--address", "b"}, {"route", "set", "--host", "a", "--address", "b:0"},
		{"route", "set", "--host", "a", "--address", "-oX=y"}, {"route", "set", "--host", "a", "--address", ""}, {"route", "set", "--host", "a", "--relay-only", "--agent"},
		{"redeem", "--stdin", "--relay-only"}, {"redeem", "--stdin", "--relay-machine", "tower"}} {
		if code, _, stderr := runControl(t, b, terminalOf(), args...); code == 0 || len(*b.asked) != 0 {
			t.Errorf("%v: code %d, asked %v, stderr %q", args, code, *b.asked, stderr)
		}
	}
}

func TestEachRefusedWayNamesTheNextStep(t *testing.T) {
	for code, want := range map[string]string{control.CodeNotCoupled: "qhost control hosts", control.CodeRouteInvalid: "qrelay right list",
		control.CodeRouteLast: "sudo qhost control route set", control.CodeRouteTaken: "two names"} {
		b := newFake(false, nil)
		b.failures[control.ControlRouteSetCommand] = control.NewError(code, "the message of "+code)
		exit, _, stderr := runControl(t, b, terminalOf(), "route", "set", "--host", "a", "--relay-only")
		if exit == 0 || !strings.Contains(stderr, "the message of "+code) || !strings.Contains(stderr, want) {
			t.Errorf("%s: code %d, stderr %q", code, exit, stderr)
		}
	}
}

func TestAWayOverQrelayThatFailsNamesWhatItsUserHasToDo(t *testing.T) {
	for _, c := range []struct {
		own          bool
		want, refuse string
	}{{false, "sudo systemctl restart qhost", "Your own user"}, {true, "join the group qrelay-users, log in again", "systemctl"}} {
		b := newFake(c.own, map[string]any{
			control.HostsCommand: control.HostsResult{AreaOn: true, Hosts: []control.HostEntry{{Name: "198.51.100.7", Address: "198.51.100.7", Port: 22, Relay: tower(),
				State: control.HostUnreachable, Reason: control.CodeRelayDenied, ReasonDetail: "your user may not", Route: control.RouteDirect}}},
			control.ControlRekeyCommand: control.RekeyResult{Hosts: []control.RekeyHost{{Name: "a", Reason: control.CodeRelayDenied, Detail: "your user may not"}}}})
		b.failures[control.ControlProposeCommand] = control.NewError(control.CodeRelayDenied, "x")
		b.failures[control.ControlRedeemCommand] = control.NewError(control.CodeRelayDenied, "x")
		for _, args := range [][]string{{"hosts"}, {"rekey", "--confirm"}, {"propose", "updates", "--host", "a"}, {"redeem"}} {
			term := typing(t, new([]string), "a token")
			term.Secret = func(string) (string, error) { return "a token", nil }
			_, stdout, stderr := runControl(t, b, term, args...)
			if all := stdout + stderr; !strings.Contains(all, c.want) || strings.Contains(all, c.refuse) {
				t.Errorf("own %v, %v: %q", c.own, args, all)
			}
		}
	}
}

func TestHostsShowTheWayUsedLastAndTheOneOverQrelay(t *testing.T) {
	rows := hostsCollection([]control.HostEntry{
		{Name: "198.51.100.7", Address: "198.51.100.7", Port: 22, Relay: tower(), State: control.HostUnreachable, Reason: control.CodeRelayUnreachable, ReasonDetail: "no client runs", Route: control.RouteDirect},
		{Name: "tower (Ada)", Relay: tower(), State: control.HostUnreachable, Reason: control.CodeRelayMissing},
		{Name: "198.51.100.8", Address: "198.51.100.8", Port: 22, State: control.HostReachable},
	}).Rows
	if rows[0]["route"] != "direct" || rows[0]["relay"] != "Ada/tower/ssh" ||
		rows[0]["reason"] != "both ways failed: there is no direct connection, and the host is not reached over qrelay: no client runs" {
		t.Errorf("row = %v", rows[0])
	}
	if rows[1]["route"] != "" || rows[1]["reason"] != "the program qrelay is not installed here" {
		t.Errorf("row = %v", rows[1])
	}
	if rows[2]["route"] != "" || rows[2]["relay"] != "" {
		t.Errorf("row = %v", rows[2])
	}
}

func TestTheOwnStationCouplesAHostOverQrelayAndChangesItsWays(t *testing.T) {
	r := &ownRun{t: t, dir: filepath.Join(t.TempDir(), "control"), host: pairclienttest.StartInvited(t, "office", backupKey)}
	pairclienttest.StartRelay(t, r.host.HostPort())
	code, stdout, stderr := r.run(r.host.Token+"\n", []string{passphrase, passphrase}, "redeem", "--stdin", "--output", "json",
		"--relay-person", "Ada", "--relay-machine", "tower", "--relay-only")
	if code != 0 || !strings.Contains(stdout, `"name":"tower (Ada)"`) || !strings.Contains(stderr, "Coupled with tower (Ada) over qrelay") {
		t.Fatalf("redeem: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if name := r.hosts(); name != "tower (Ada)" {
		t.Fatalf("name = %q", name)
	}
	code, stdout, stderr = r.run("", []string{passphrase}, "route", "set", "--host", "tower (Ada)", "--address", r.host.HostPort(), "--output", "json")
	var res map[string]any
	if err := json.Unmarshal([]byte(stdout), &res); err != nil || code != 0 || res["name"] != r.host.HostPort() || res["relay"] != "Ada/tower/ssh" {
		t.Fatalf("set: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if code, _, stderr = r.run("", []string{passphrase}, "route", "clear", "--host", r.host.HostPort()); code != 0 {
		t.Fatalf("clear: code %d, stderr %q", code, stderr)
	}
}
