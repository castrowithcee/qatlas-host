package hostchange

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// sshExtExec plays ufw for the rules of one network on top of the invented firewall host.
type sshExtExec struct {
	w *fwWorld
	u *routeUfw
}

func (e sshExtExec) Run(ctx context.Context, c Command) ([]byte, error) {
	if !c.Builtin && c.Argv[0] == "ufw" && slices.Contains(c.Argv, "from") {
		e.w.calls = append(e.w.calls, c.Display())
		return nil, e.u.run(c)
	}
	return e.w.Run(ctx, c)
}

type sshExtFixture struct {
	w      *fwWorld
	r      *Runner
	orders []time.Time
	login  netip.Addr
}

const (
	vpnNet    = "10.99.0.0/24"
	sshPort   = "2222"
	worldRule = "### tuple ### allow tcp 2222 0.0.0.0/0 any 0.0.0.0/0 in"
)

// newSSHExtFixture is a host that is the hub of a VPN, with SSH open for everyone on port 2222.
func newSSHExtFixture(t *testing.T) *sshExtFixture {
	t.Helper()
	w, fr := newFirewallFixture(t, "ufw")
	for _, d := range []string{"etc/qhost", "sys/class/net/" + vpnhub.Interface} {
		if err := os.MkdirAll(w.path(d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	s, err := vpnhub.ParseSettings("vpn.example.org", "", "")
	if err != nil {
		t.Fatal(err)
	}
	hub := vpnhub.NewHub(s)
	state, err := vpnhub.State{Hub: &hub}.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.path(vpnhub.StatePath), state, 0o640); err != nil {
		t.Fatal(err)
	}
	old := vpnRoot
	vpnRoot = w.root
	t.Cleanup(func() { vpnRoot = old })
	reg := NewRegistry()
	if err := RegisterFirewallActions(reg, w.host()); err != nil {
		t.Fatal(err)
	}
	if err := RegisterSSHExternalActions(reg, VPNHost{Firewall: w.host()}); err != nil {
		t.Fatal(err)
	}
	f := &sshExtFixture{w: w, login: netip.MustParseAddr("10.99.0.7")}
	clock := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	f.r = &Runner{Registry: reg, Journal: fr.Journal, Exec: sshExtExec{w, &routeUfw{root: w.root}}, SudoUID: 1000,
		Now: func() time.Time { clock = clock.Add(time.Second); return clock },
		OrderRevert: func(_ context.Context, _ string, at time.Time) error {
			f.orders = append(f.orders, at)
			return nil
		},
		LoginAddr: func() (netip.Addr, error) { return f.login, nil }}
	return f
}

func (f *sshExtFixture) rules(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(f.w.path("etc/ufw/user.rules"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (f *sshExtFixture) apply(t *testing.T, action string) Entry {
	t.Helper()
	res, err := f.r.Apply(t.Context(), action, []string{vpnNet}, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed {
		t.Fatalf("%s: %v %+v", action, err, res.Entry)
	}
	return res.Entry
}

func (f *sshExtFixture) refused(action string, args ...string) error {
	f.w.calls = nil
	_, err := f.r.Apply(context.Background(), action, args, nil)
	if err == nil {
		return errors.New("applied")
	}
	return err
}

func TestSSHCloseExternalAllowsTheNetworkOfTheVPNOnly(t *testing.T) {
	f := newSSHExtFixture(t)
	e := f.apply(t, ActionSSHCloseExternal)
	checkSSHCloseRules(t, f)
	checkSSHCloseCommands(t, e)
	for _, p := range f.w.list(t) {
		if p.Port == 2222 {
			t.Errorf("the port is still listed as open for everyone: %+v", p)
		}
	}
	if !e.Reversible || e.RevertAt.IsZero() || len(f.orders) != 1 || !f.orders[0].Equal(e.RevertAt) {
		t.Fatalf("no deadline ordered: %+v orders %v", e, f.orders)
	}
	if got := e.RevertAt.Sub(e.RevertOrderedAt); got < SSHCloseRevertAfter || got > SSHCloseRevertAfter+2*time.Second {
		t.Errorf("deadline %v", got)
	}
	for _, s := range []string{"console of your provider", "qhost host confirm", "VPN"} {
		if !strings.Contains(e.Sentence, s) {
			t.Errorf("the sentence does not say %q: %s", s, e.Sentence)
		}
	}
}

func checkSSHCloseRules(t *testing.T, f *sshExtFixture) {
	t.Helper()
	rules := f.rules(t)
	if strings.Contains(rules, worldRule) {
		t.Errorf("SSH stays open for everyone:\n%s", rules)
	}
	if !strings.Contains(rules, "### tuple ### allow tcp 2222 0.0.0.0/0 any "+vpnNet+" in comment=") {
		t.Errorf("no rule for the network of the VPN:\n%s", rules)
	}
	reason := ""
	rs, _ := hostfirewall.ReadUFWRules(os.DirFS(f.w.root))
	for _, r := range rs {
		if r.Low == 2222 && !r.Everyone {
			reason = r.Reason
		}
	}
	if reason != SSHCloseReason {
		t.Errorf("reason of the rule %q", reason)
	}
}

func checkSSHCloseCommands(t *testing.T, e Entry) {
	t.Helper()
	// The rule that lets the network in comes before the one that closes the port, so a login is never locked out.
	want := []string{"ufw allow from " + vpnNet + " to any port 2222 proto tcp comment 'SSH from the VPN only'", "ufw --force delete allow 2222/tcp"}
	if got := e.Commands; len(got) < 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("commands %q, want %q first", got, want)
	}
}

func TestSSHCloseExternalNeedsADeadline(t *testing.T) {
	f := newSSHExtFixture(t)
	plan, err := f.r.Registry.Preview(ActionSSHCloseExternal, []string{vpnNet})
	if err != nil || plan.RevertAfter != SSHCloseRevertAfter || !plan.NeedsRevertAfter {
		t.Fatalf("%+v %v", plan, err)
	}
	plan.RevertAfter = 0
	if err := CheckRevertAfter(plan); err == nil {
		t.Error("a closing without a deadline is accepted")
	}
	for _, c := range plan.Commands {
		if !c.Builtin && slices.Contains(c.Argv, "22") {
			t.Errorf("the preview names a port it did not read: %s", c.Display())
		}
	}
	f.r.OrderRevert = nil
	if err := f.refused(ActionSSHCloseExternal, vpnNet); !strings.Contains(err.Error(), "deadline") || strings.Contains(f.rules(t), vpnNet) {
		t.Errorf("without a way to take it back: %v", err)
	}
}

func TestSSHCloseExternalRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		set  func(*sshExtFixture)
		args []string
		want string
	}{
		"network of the caller": {nil, []string{"192.0.2.0/24"}, "not 192.0.2.0/24"},
		"no network":            {nil, nil, "needs the network"},
		"everyone":              {nil, []string{"0.0.0.0/0"}, "not a network"},
		"no vpn": {func(f *sshExtFixture) { _ = os.Remove(f.w.path(vpnhub.StatePath)) }, []string{vpnNet},
			"neither the hub nor a member"},
		"vpn down":    {func(f *sshExtFixture) { _ = os.Remove(f.w.path("sys/class/net/" + vpnhub.Interface)) }, []string{vpnNet}, "VPN is down"},
		"firewalld":   {func(f *sshExtFixture) { f.w.kind = "firewalld" }, []string{vpnNet}, "firewalld"},
		"no firewall": {func(f *sshExtFixture) { f.w.kind = "none" }, []string{vpnNet}, "ufw"},
		"two ports":   {func(f *sshExtFixture) { f.w.sshPorts = []int{22, 2222} }, []string{vpnNet}, "single port"},
		"port unknown": {func(f *sshExtFixture) { f.w.sshPorts, f.w.sshErr = nil, errors.New("no sshd") }, []string{vpnNet},
			"cannot read the port"},
	} {
		f := newSSHExtFixture(t)
		if c.set != nil {
			c.set(f)
		}
		before := f.rules(t)
		if err := f.refused(ActionSSHCloseExternal, c.args...); !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
		if f.rules(t) != before || len(f.w.calls) != 0 {
			t.Errorf("%s: the firewall changed: %q", name, f.w.calls)
		}
	}
}

func TestSSHCloseExternalWorksForAMember(t *testing.T) {
	st := vpnhub.State{Membership: &vpnhub.Membership{Address: "10.99.0.2/24"}}
	if n, err := SSHExternalNetwork(st); err != nil || n.String() != vpnNet {
		t.Errorf("member: %v %v", n, err)
	}
	if _, err := SSHExternalNetwork(vpnhub.State{}); err == nil {
		t.Error("a host without VPN may close SSH")
	}
}

func TestSSHCloseExternalIsRefusedTwice(t *testing.T) {
	f := newSSHExtFixture(t)
	f.apply(t, ActionSSHCloseExternal)
	if err := f.refused(ActionSSHCloseExternal, vpnNet); !strings.Contains(err.Error(), "nothing to close") {
		t.Errorf("a second closing: %v", err)
	}
}

func TestSSHOpenExternalOpensForEveryoneWithoutDeadline(t *testing.T) {
	f := newSSHExtFixture(t)
	f.apply(t, ActionSSHCloseExternal)
	f.orders = nil
	e := f.apply(t, ActionSSHOpenExternal)
	rules := f.rules(t)
	if !strings.Contains(rules, worldRule+" comment=") || strings.Contains(rules, vpnNet) {
		t.Errorf("rules after opening:\n%s", rules)
	}
	if !e.RevertAt.IsZero() || len(f.orders) != 0 {
		t.Errorf("opening has a deadline: %+v", e)
	}
	if !slices.Contains(f.w.list(t), hostfirewall.OpenPort{Port: 2222, Protocol: "tcp", Reason: SSHPortReason}) {
		t.Errorf("list %+v", f.w.list(t))
	}
	// The rule for everyone comes before the one that is deleted.
	if len(e.Commands) < 1 || !strings.HasPrefix(e.Commands[0], "ufw allow 2222/tcp") || !strings.Contains(strings.Join(e.Commands, "\n"), "delete allow from "+vpnNet) {
		t.Errorf("commands %q", e.Commands)
	}
	if err := f.refused(ActionSSHOpenExternal, vpnNet); !strings.Contains(err.Error(), "nothing to open") {
		t.Errorf("opening an open SSH: %v", err)
	}
}

func TestSSHOpenExternalLeavesARuleOfTheAdminAlone(t *testing.T) {
	f := newSSHExtFixture(t)
	if err := f.refused(ActionSSHOpenExternal, vpnNet); !strings.Contains(err.Error(), "nothing to open") {
		t.Errorf("%v", err)
	}
	f.w.calls = nil
	b, _ := os.ReadFile(f.w.path("etc/ufw/user.rules"))
	rule := "### tuple ### allow tcp 2222 0.0.0.0/0 any " + vpnNet + " in\n"
	if err := os.WriteFile(f.w.path("etc/ufw/user.rules"), append(b, rule...), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.refused(ActionSSHOpenExternal, vpnNet); !strings.Contains(err.Error(), "nothing to open") || len(f.w.calls) != 0 {
		t.Errorf("a rule without our reason: %v %q", err, f.w.calls)
	}
}

func TestSSHCloseExternalUndoPutsEverythingBack(t *testing.T) {
	f := newSSHExtFixture(t)
	rules := f.rules(t)
	e := f.apply(t, ActionSSHCloseExternal)
	if _, err := f.r.Undo(t.Context(), e.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.rules(t); !strings.Contains(got, worldRule) || strings.Contains(got, vpnNet) {
		t.Errorf("rules after the undo:\n%s\nbefore:\n%s", got, rules)
	}
	// There was no list before the change, so the undo puts none back.
	if _, err := os.Stat(f.w.path(hostfirewall.PortsFile)); err == nil {
		t.Errorf("the list of open ports stayed: %+v", f.w.list(t))
	}
	// The reason of the rule that was closed comes back too.
	if r, _ := hostfirewall.ReadUFWRules(os.DirFS(f.w.root)); len(r) == 0 || r[0].Reason != "demo ssh" {
		t.Errorf("rules %+v", r)
	}
}

func TestSSHOpenExternalUndoClosesAgain(t *testing.T) {
	f := newSSHExtFixture(t)
	f.apply(t, ActionSSHCloseExternal)
	e := f.apply(t, ActionSSHOpenExternal)
	if _, err := f.r.Undo(t.Context(), e.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.rules(t); strings.Contains(got, worldRule) || !strings.Contains(got, vpnNet) {
		t.Errorf("rules:\n%s", got)
	}
}

func TestSSHCloseExternalIsTakenBackAtItsDeadline(t *testing.T) {
	f := newSSHExtFixture(t)
	before := f.rules(t)
	e := f.apply(t, ActionSSHCloseExternal)
	f.r.Now = func() time.Time { return e.RevertAt.Add(time.Second) }
	if _, err := f.r.RevertDue(t.Context(), e.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.rules(t); !strings.Contains(got, worldRule) || strings.Contains(got, vpnNet) {
		t.Errorf("rules after the deadline:\n%s\nbefore:\n%s", got, before)
	}
}

func TestSSHCloseExternalIsConfirmedFromTheVPNOnly(t *testing.T) {
	f := newSSHExtFixture(t)
	e := f.apply(t, ActionSSHCloseExternal)
	later := loginAt(e.RevertOrderedAt.Add(time.Minute))
	for name, set := range map[string]func(){
		"outside":      func() { f.login = netip.MustParseAddr("192.0.2.7") },
		"next network": func() { f.login = netip.MustParseAddr("10.99.1.7") },
		"unknown": func() {
			f.r.LoginAddr = func() (netip.Addr, error) { return netip.Addr{}, errors.New("no SSH_CONNECTION") }
		},
		"no way": func() { f.r.LoginAddr = nil },
	} {
		set()
		if _, err := f.r.Confirm(e.ID, later); !errors.Is(err, ErrNoNewLogin) {
			t.Errorf("%s: %v", name, err)
		}
		if stored, _ := f.r.Journal.Get(e.ID); !stored.RevertOpen() {
			t.Fatalf("%s: a refused confirmation closed the deadline", name)
		}
	}
	f.login = netip.MustParseAddr("10.99.0.7")
	f.r.LoginAddr = func() (netip.Addr, error) { return f.login, nil }
	if got, err := f.r.Confirm(e.ID, later); err != nil || got.ConfirmedAt.IsZero() || got.RevertOpen() {
		t.Fatalf("a login through the VPN: %+v %v", got, err)
	}
}

func TestLoginAddrIsTheClientAddressOfTheConnection(t *testing.T) {
	p := newFakeProc(t)
	p.add(400, 1, 500, "sshd", "/usr/sbin/sshd")
	p.add(950, 400, 80000, "sshd-session", "/usr/lib/openssh/sshd-session")
	p.add(951, 950, 80010, "bash", "/usr/bin/bash")
	p.add(953, 951, 80030, "qhost", "/usr/local/bin/qhost")
	for env, want := range map[string]string{
		"SSH_CONNECTION=10.99.0.7 50122 10.99.0.1 22\x00":           "10.99.0.7",
		"SSH_CONNECTION=::ffff:192.0.2.7 50122 198.51.100.3 22\x00": "192.0.2.7",
		"SSH_CONNECTION=2001:db8::7 50122 2001:db8::1 22\x00":       "2001:db8::7",
		"HOME=/home/demo-user\x00":                                  "",
		"SSH_CONNECTION=not-an-address 1 2 3\x00":                   "",
	} {
		if err := os.WriteFile(p.root+"/951/environ", []byte(env), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := LoginAddr(p.root, 953)
		if (err == nil) != (want != "") || (err == nil && got.String() != want) {
			t.Errorf("%q: %v %v, want %q", env, got, err, want)
		}
	}
}

func TestSSHExternalStateFollowsTheRules(t *testing.T) {
	f := newSSHExtFixture(t)
	h := VPNHost{Firewall: f.w.host()}
	if got, network := h.SSHExternalState(t.Context()); got != SSHExternalEveryone || network != vpnNet {
		t.Fatalf("open host: %q %q", got, network)
	}
	f.apply(t, ActionSSHCloseExternal)
	if got, _ := h.SSHExternalState(t.Context()); got != SSHExternalVPN {
		t.Fatalf("closed host: %q", got)
	}
	f.apply(t, ActionSSHOpenExternal)
	if got, _ := h.SSHExternalState(t.Context()); got != SSHExternalEveryone {
		t.Fatalf("opened again: %q", got)
	}
}

func TestSSHCloseTrialIsTheClosingThatStillWaits(t *testing.T) {
	at := time.Date(2030, 1, 2, 3, 0, 0, 0, time.UTC)
	entries := []Entry{
		{ID: "a", Action: ActionSSHCloseExternal, Result: ResultApplied, RevertAt: at, ConfirmedAt: at},
		{ID: "b", Action: ActionSSHPort, Result: ResultApplied, RevertAt: at},
		{ID: "c", Action: ActionSSHCloseExternal, Result: ResultApplied, RevertAt: at},
	}
	if e, ok := SSHCloseTrial(entries); !ok || e.ID != "c" {
		t.Fatalf("got %+v %v", e, ok)
	}
	if _, ok := SSHCloseTrial(entries[:2]); ok {
		t.Fatal("a confirmed closing or another action waits")
	}
}
