package assess

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/host/hostsecurity"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

var testNow = time.Date(2030, 5, 6, 7, 8, 9, 0, time.UTC)

// world is an invented host. The zero value after newWorld is a healthy Ubuntu host with root.
type world struct {
	root    bool
	files   fstest.MapFS
	sshd    string // output of sshd -T; empty means no SSH server
	active  map[string]bool
	aptList string
	fw      firewall.Report
	users   []hostadmin.User
}

const hardenedSSHD = "passwordauthentication no\nkbdinteractiveauthentication no\npermitrootlogin no\npubkeyauthentication yes\nport 22\n"

func newWorld() *world {
	return &world{
		root: true,
		files: fstest.MapFS{
			"etc/os-release":                     {Data: []byte("ID=ubuntu\nID_LIKE=debian\n")},
			"etc/default/ufw":                    {Data: []byte("IPV6=yes\nDEFAULT_INPUT_POLICY=\"DROP\"\n")},
			"var/lib/dpkg/status":                {Data: []byte("Package: unattended-upgrades\nStatus: install ok installed\n")},
			"etc/apt/apt.conf.d/20auto-upgrades": {Data: []byte("APT::Periodic::Unattended-Upgrade \"1\";\n")},
		},
		sshd:    hardenedSSHD,
		active:  map[string]bool{"fail2ban": true, "apt-daily-upgrade.timer": true, "apt-daily.timer": true},
		aptList: "Listing...\n",
		fw: firewall.Report{Kind: firewall.KindUFW, Control: firewall.ControlCanLead, Active: true, Rules: firewall.RulesRead,
			Ports: []firewall.Port{{Protocol: "tcp", Address: "0.0.0.0", Port: 22, Origin: firewall.OriginHost, Reach: firewall.ReachOpen, Reason: "demo ssh"}}},
	}
}

func (w *world) env() Env {
	run := func(_ context.Context, name string, args ...string) ([]byte, error) {
		switch name {
		case "sshd":
			if w.sshd == "" {
				return nil, errors.New("not found")
			}
			return []byte(w.sshd), nil
		case "apt":
			return []byte(w.aptList), nil
		case "apt-get":
			return nil, nil
		case "systemctl":
			unit := args[len(args)-1]
			state := "inactive"
			if w.active[unit] {
				state = "active"
			}
			if args[0] == "show" {
				return []byte("ActiveState=" + state + "\nUnitFileState=enabled\n"), nil
			}
			return []byte(state + "\n"), nil
		}
		return nil, errors.New("unexpected " + name)
	}
	return Env{
		Host:     hostfirewall.Env{FS: w.files, Run: run, IsRoot: func() bool { return w.root }},
		Pkg:      pkgmgr.Env{FS: w.files, Run: run, Now: func() time.Time { return testNow }},
		Firewall: func(context.Context) firewall.Report { return w.fw },
		Users:    func() ([]hostadmin.User, error) { return w.users, nil },
		Now:      func() time.Time { return testNow },
	}
}

func (w *world) run() Report { return Run(context.Background(), w.env()) }

func ids(fs []Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.ID)
	}
	return out
}

func (r Report) check(id string) Check {
	for _, c := range r.Checks {
		if c.ID == id {
			return c
		}
	}
	return Check{}
}

func (r Report) finding(id string) Finding {
	for _, f := range r.Findings {
		if f.ID == id {
			return f
		}
	}
	return Finding{}
}

func TestHealthyHostHasNoFindingAndFullScore(t *testing.T) {
	r := newWorld().run()
	if len(r.Findings) != 0 || r.Score != 100 || !r.CheckedWithRoot || !r.CheckedAt.Equal(testNow) {
		t.Fatalf("%+v", r)
	}
	for _, c := range r.Checks {
		if c.State != StateOK {
			t.Errorf("check %s is %s: %s", c.ID, c.State, c.Note)
		}
	}
}

func TestSSHFindings(t *testing.T) {
	w := newWorld()
	w.sshd = "passwordauthentication yes\nkbdinteractiveauthentication no\npermitrootlogin yes\npubkeyauthentication yes\n"
	r := w.run()
	if got := ids(r.Findings); !slices.Equal(got, []string{"ssh.password", "ssh.root-login"}) {
		t.Fatalf("findings %v", got)
	}
	f := r.finding("ssh.password")
	if f.Urgency != Critical || f.Fix == nil || f.Fix.Action != hostchange.ActionSSHHarden || f.Why == "" {
		t.Errorf("%+v", f)
	}
	w.sshd = strings.Replace(hardenedSSHD, "permitrootlogin no", "permitrootlogin prohibit-password", 1)
	if r := w.run(); len(r.Findings) != 0 {
		t.Errorf("key-only root login is no finding: %v", ids(r.Findings))
	}
}

func TestSSHNeedsRootAndNoServer(t *testing.T) {
	w := newWorld()
	w.root = false
	if c := w.run().check("ssh"); c.State != StateNeedsRoot {
		t.Errorf("without root: %+v", c)
	}
	w.root, w.sshd = true, ""
	if c := w.run().check("ssh"); c.State != StateNotSetUp {
		t.Errorf("no SSH server: %+v", c)
	}
}

func TestFirewallChecks(t *testing.T) {
	w := newWorld()
	w.fw = firewall.Report{Kind: firewall.KindNone, Rules: firewall.RulesRead}
	r := w.run()
	if f := r.finding("firewall.inactive"); f.Urgency != Critical || f.Fix != nil {
		t.Errorf("%+v", f)
	}
	if r.check("port-reasons").State != StateUnavailable {
		t.Errorf("ports without a firewall: %+v", r.check("port-reasons"))
	}
	w.root = false
	if c := w.run().check("firewall"); c.State != StateNeedsRoot {
		t.Errorf("none without root: %+v", c)
	}
	w = newWorld()
	w.files["etc/default/ufw"] = &fstest.MapFile{Data: []byte("DEFAULT_INPUT_POLICY=\"ACCEPT\"\n")}
	if f := w.run().finding("firewall.default-allow"); f.Urgency != Critical {
		t.Errorf("%+v", f)
	}
	delete(w.files, "etc/default/ufw")
	if c := w.run().check("firewall"); c.State != StateUnavailable {
		t.Errorf("%+v", c)
	}
	w.fw.Kind = firewall.KindNftables
	if c := w.run().check("firewall"); c.State != StateOK || c.Note == "" {
		t.Errorf("another firewall: %+v", c)
	}
}

func TestPortsWithoutReason(t *testing.T) {
	w := newWorld()
	w.fw.Ports = append(w.fw.Ports,
		firewall.Port{Protocol: "tcp", Address: "0.0.0.0", Port: 8080, Origin: firewall.OriginHost, Reach: firewall.ReachOpen},
		firewall.Port{Protocol: "tcp", Address: "::", Port: 8080, Origin: firewall.OriginHost, Reach: firewall.ReachOpen},
		firewall.Port{Protocol: "tcp", Address: "127.0.0.1", Port: 5432, Origin: firewall.OriginHost, Reach: firewall.ReachLocal},
		firewall.Port{Protocol: "tcp", Address: "0.0.0.0", Port: 9000, Origin: firewall.OriginHost, Reach: firewall.ReachBlocked})
	r := w.run()
	if got := ids(r.Findings); !slices.Equal(got, []string{"port-reason:tcp/8080"}) {
		t.Fatalf("findings %v", got)
	}
	if r.Findings[0].Urgency != Note || r.Findings[0].Fix != nil {
		t.Errorf("ufw keeps the reason in the rule, no fix: %+v", r.Findings[0])
	}
	w.fw.Kind = firewall.KindNftables
	f := w.run().finding("port-reason:tcp/8080")
	if f.Fix == nil || f.Fix.Action != hostchange.ActionFirewallReasonSet || f.Fix.Input != "reason" || !slices.Equal(f.Fix.Args, []string{"8080", "tcp"}) {
		t.Errorf("%+v", f.Fix)
	}
	w.root, w.fw.Rules = false, firewall.RulesNeedRoot
	if c := w.run().check("port-reasons"); c.State != StateNeedsRoot {
		t.Errorf("%+v", c)
	}
	w.root, w.fw.Rules = true, firewall.RulesFailed
	if c := w.run().check("port-reasons"); c.State != StateUnavailable {
		t.Errorf("%+v", c)
	}
}

func TestContainerPortsAroundTheFirewall(t *testing.T) {
	w := newWorld()
	w.fw.Ports = append(w.fw.Ports,
		firewall.Port{Protocol: "tcp", Address: "0.0.0.0", Port: 3000, Origin: firewall.OriginContainer, Container: "demo-web", Engine: "system", Reach: firewall.ReachOpen},
		firewall.Port{Protocol: "tcp", Address: "127.0.0.1", Port: 3001, Origin: firewall.OriginContainer, Container: "demo-db", Reach: firewall.ReachLocal})
	r := w.run()
	f := r.finding("container-port:tcp/3000")
	if f.Urgency != Important || !strings.Contains(f.Subject, "demo-web") {
		t.Fatalf("%+v (all %v)", f, ids(r.Findings))
	}
	if len(r.Findings) != 1 {
		t.Errorf("a container port is no port-reason finding: %v", ids(r.Findings))
	}
	w.fw.Ports[1].Reach = firewall.ReachUnknown
	w.fw.Ports = w.fw.Ports[:2]
	if c := w.run().check("container-ports"); c.State != StateUnavailable {
		t.Errorf("%+v", c)
	}
}

func TestSecurityUpdatesAndReboot(t *testing.T) {
	w := newWorld()
	w.aptList = "Listing...\nbash/jammy-updates,jammy-security 5.1 amd64 [upgradable from: 5.0]\nzlib/jammy-updates 1.2 amd64 [upgradable from: 1.1]\n"
	w.files["run/reboot-required"] = &fstest.MapFile{}
	r := w.run()
	f := r.finding("updates.security")
	if f.Urgency != Important || f.Fix == nil || f.Fix.Action != hostchange.ActionPackagesUpgradeSecurity || !slices.Equal(f.Fix.Args, []string{"bash"}) {
		t.Errorf("%+v", f)
	}
	if rb := r.finding("updates.reboot"); rb.Fix == nil || rb.Fix.Action != hostchange.ActionHostReboot {
		t.Errorf("%+v", rb)
	}
	delete(w.files, "etc/os-release")
	if c := w.run().check("security-updates"); c.State != StateNotSetUp {
		t.Errorf("no package manager: %+v", c)
	}
}

func TestAutoUpdates(t *testing.T) {
	w := newWorld()
	delete(w.files, "var/lib/dpkg/status")
	f := w.run().finding("updates.auto")
	if f.Fix == nil || f.Fix.Action != hostchange.ActionUpdatesAutoSetup || f.Fix.Args[len(f.Fix.Args)-1] != "install" {
		t.Fatalf("%+v", f)
	}
	w = newWorld()
	w.active["apt-daily-upgrade.timer"] = false
	if f := w.run().finding("updates.auto"); f.Fix == nil || f.Fix.Args[len(f.Fix.Args)-1] == "install" {
		t.Errorf("an installed package is not installed again: %+v", f)
	}
	delete(w.files, "etc/os-release")
	if c := w.run().check("auto-updates"); c.State != StateNotSetUp {
		t.Errorf("%+v", c)
	}
}

func TestBanTool(t *testing.T) {
	w := newWorld()
	w.active["fail2ban"] = false
	f := w.run().finding("bans.none")
	if f.Fix == nil || f.Fix.Action != hostchange.ActionRecipeInstall || !slices.Equal(f.Fix.Args, []string{"fail2ban"}) {
		t.Fatalf("%+v", f)
	}
	w.active["crowdsec"] = true
	if r := w.run(); len(r.Findings) != 0 {
		t.Errorf("CrowdSec bans too: %v", ids(r.Findings))
	}
}

func TestBanToolNamesTheNumberOfBans(t *testing.T) {
	w := newWorld()
	w.active["fail2ban"] = true
	env := w.env()
	if c := Run(context.Background(), env).check("ban-tool"); c.State != StateOK || c.Note != "" {
		t.Errorf("no way to count: %+v", c)
	}
	for _, tc := range []struct {
		n    int
		err  error
		want string
	}{{3, nil, "3 addresses are banned now"}, {1, nil, "1 address is banned now"}, {0, nil, "0 addresses are banned now"},
		{0, errors.New("no root helper"), "the number of banned addresses could not be read"}} {
		env.Bans = func(context.Context) (int, error) { return tc.n, tc.err }
		if c := Run(context.Background(), env).check("ban-tool"); c.State != StateOK || c.Note != tc.want {
			t.Errorf("%d, %v: %+v", tc.n, tc.err, c)
		}
	}
	w.active["fail2ban"] = false
	env = w.env()
	env.Bans = func(context.Context) (int, error) { t.Error("bans read without a tool"); return 0, nil }
	if r := Run(context.Background(), env); r.check("ban-tool").State != StateFindings || r.finding("bans.none").ID == "" {
		t.Errorf("%+v", r.Checks)
	}
}

func TestAdminUsersAndSudoWithoutPassword(t *testing.T) {
	w := newWorld()
	w.users = []hostadmin.User{{Name: "demo-admin", Admin: true}, {Name: "demo-user"}, {Name: "root", Admin: true, System: true}}
	w.files["etc/sudoers"] = &fstest.MapFile{Data: []byte("Defaults env_reset\n# demo ALL=(ALL) NOPASSWD:ALL\nroot ALL=(ALL:ALL) ALL\n%sudo ALL=(ALL:ALL) ALL\n")}
	w.files["etc/sudoers.d/90-demo"] = &fstest.MapFile{Data: []byte("demo-admin ALL=(ALL) NOPASSWD:ALL\ndemo-svc ALL=(root) NOPASSWD: /usr/bin/systemctl restart demo\n%ops ALL=(ALL) NOPASSWD: SETENV: ALL\n")}
	w.files["etc/sudoers.d/90-demo.bak"] = &fstest.MapFile{Data: []byte("ignored ALL=(ALL) NOPASSWD:ALL\n")}
	r := w.run()
	want := []string{"sudo-no-password:%ops", "sudo-no-password:demo-admin", "admin:demo-admin"}
	if !slices.Equal(ids(r.Findings), want) {
		t.Fatalf("findings %v, want %v", ids(r.Findings), want)
	}
	if r.Findings[0].Urgency != Important || r.Findings[2].Urgency != Note {
		t.Errorf("%+v", r.Findings)
	}
	w.root = false
	if c := w.run().check("sudo-no-password"); c.State != StateNeedsRoot {
		t.Errorf("%+v", c)
	}
}

func TestWithoutRootEveryRootCheckSaysSoAndTheReportSaysHow(t *testing.T) {
	w := newWorld()
	w.root = false
	w.fw.Rules = firewall.RulesNeedRoot
	r := w.run()
	if r.CheckedWithRoot {
		t.Error("checked with root")
	}
	for _, id := range []string{"ssh", "port-reasons", "container-ports", "sudo-no-password"} {
		if c := r.check(id); c.State != StateNeedsRoot || c.Note == "" {
			t.Errorf("%s: %+v", id, c)
		}
	}
	if len(r.Findings) != 0 || !slices.Contains(r.Notes, RootHint) {
		t.Errorf("%+v", r)
	}
}

func TestScoreWeighsCriticalFindingsMoreAndAcceptedNotAtAll(t *testing.T) {
	counts, s := score([]Finding{{Urgency: Critical}})
	if s != 75 || counts.Critical != 1 {
		t.Errorf("one critical: %d %+v", s, counts)
	}
	if _, s := score([]Finding{{Urgency: Important}, {Urgency: Important}, {Urgency: Important}}); s <= 75 {
		t.Errorf("three important findings must weigh less than one critical: %d", s)
	}
	if _, s := score(make([]Finding, 0)); s != 100 {
		t.Errorf("no findings: %d", s)
	}
	many := make([]Finding, 10)
	for i := range many {
		many[i].Urgency = Critical
	}
	if _, s := score(many); s != 0 {
		t.Errorf("the score does not go below 0: %d", s)
	}
}

func TestAcceptedFindingsListedWithReasonAndDoNotCount(t *testing.T) {
	w := newWorld()
	w.sshd = "passwordauthentication yes\nkbdinteractiveauthentication no\npermitrootlogin no\npubkeyauthentication yes\n"
	before := w.run()
	w.files[hostsecurity.File[1:]] = &fstest.MapFile{Data: hostsecurity.Content([]hostsecurity.Accepted{
		{ID: "ssh.password", Reason: "demo host is behind a VPN", Time: testNow}, {ID: "admin:gone-user", Reason: "demo", Time: testNow}})}
	after := w.run()
	if before.Score != 75 || after.Score != 100 || len(after.Findings) != 0 {
		t.Fatalf("scores %d %d, findings %v", before.Score, after.Score, ids(after.Findings))
	}
	if len(after.Accepted) != 1 || after.Accepted[0].Accepted.Reason != "demo host is behind a VPN" || !after.Accepted[0].Accepted.Time.Equal(testNow) {
		t.Errorf("accepted %+v", after.Accepted)
	}
	if len(after.Unmatched) != 1 || after.Unmatched[0].ID != "admin:gone-user" {
		t.Errorf("unmatched %+v", after.Unmatched)
	}
	if after.Open != (Counts{}) {
		t.Errorf("accepted findings are not open: %+v", after.Open)
	}
}

func TestUnreadableAcceptedFileCountsNothingAsAccepted(t *testing.T) {
	w := newWorld()
	w.sshd = "passwordauthentication yes\npermitrootlogin no\n"
	w.files[hostsecurity.File[1:]] = &fstest.MapFile{Data: []byte(`{"format": 99, "accepted": []}`)}
	r := w.run()
	if len(r.Findings) != 1 || len(r.Notes) != 1 || !strings.Contains(r.Notes[0], "accepted findings could not be read") {
		t.Errorf("%+v", r)
	}
}

func TestFindingsAreSortedByUrgencyThenID(t *testing.T) {
	w := newWorld()
	w.sshd = "passwordauthentication yes\npermitrootlogin no\n"
	w.active["fail2ban"] = false
	w.users = []hostadmin.User{{Name: "demo-admin", Admin: true}}
	r := w.run()
	if want := []string{"ssh.password", "bans.none", "admin:demo-admin"}; !slices.Equal(ids(r.Findings), want) {
		t.Errorf("%v, want %v", ids(r.Findings), want)
	}
	if r.Open != (Counts{Critical: 1, Important: 1, Note: 1}) {
		t.Errorf("%+v", r.Open)
	}
}

// Every fix the assessment proposes names an action that exists and that a proposal may carry.
func TestEveryFixIsAProposableActionWithValidArguments(t *testing.T) {
	w := newWorld()
	w.sshd = "passwordauthentication yes\npermitrootlogin yes\n"
	delete(w.files, "var/lib/dpkg/status")
	w.active["fail2ban"] = false
	w.aptList = "Listing...\nbash/jammy-updates,jammy-security 5.1 amd64 [upgradable from: 5.0]\n"
	w.files["run/reboot-required"] = &fstest.MapFile{}
	w.fw.Kind = firewall.KindNftables
	w.fw.Ports = append(w.fw.Ports, firewall.Port{Protocol: "udp", Port: 5353, Origin: firewall.OriginHost, Reach: firewall.ReachOpen})
	checker := hostproposal.Default()
	n := 0
	for _, f := range w.run().Findings {
		if f.Fix == nil {
			continue
		}
		n++
		args := f.Fix.Args
		if f.Fix.Input == "reason" {
			args = append(slices.Clone(args), "demo reason")
		}
		if f.Fix.Action == hostchange.ActionHostReboot {
			continue // a restart is decided by a person and is not proposable
		}
		if _, err := checker.Check(f.Fix.Action, args, nil); err != nil {
			t.Errorf("%s: %s %v: %v", f.ID, f.Fix.Action, args, err)
		}
	}
	if n < 5 {
		t.Errorf("only %d findings with a fix", n)
	}
}
