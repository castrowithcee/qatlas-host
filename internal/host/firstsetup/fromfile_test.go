package firstsetup

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

const demoPassword = "demo-secret-pw-7"

var knownAreas = []string{"deploy", "control"}

func fileInput() FileInput {
	return FileInput{SuggestPort: 40222, Days: []string{"mon"}, Start: 240, Zone: "UTC", KnownAreas: knownAreas}
}

// freshState is a new host with apt, every step open and no administrator.
func freshState() State {
	f, t := false, false
	return State{Users: []hostadmin.User{{Name: "root", Locked: &f, Expired: &t}}, Port: PortDefault, Ports: []int{22},
		Facts: Facts{Firewall: "ufw", Bans: true, AreasOpen: true, Auto: pkgmgr.AutoUpdates{Supported: true}}}
}

func doneRequired(s State) State {
	s.Admin, s.Hardened, s.RootLocked = "ops", true, true
	return s
}

func fileText(t *testing.T, parts ...string) []byte {
	t.Helper()
	body := "format: 1\n" + strings.Join(parts, "\n") + "\n"
	return []byte(strings.ReplaceAll(body, "KEY", demoKey(t, "demo")))
}

const (
	adminPart  = "admin:\n  user: ops\n  keys: [\"KEY\"]\n  password: " + demoPassword
	sshPart    = "ssh:\n  harden: true\n  port: random"
	fwPart     = "firewall:\n  ports:\n    - {port: 443, reason: web traffic}\n    - {port: 53, proto: udp, reason: dns}"
	updPart    = "updates:\n  automatic: true"
	recipePart = "recipes: [fail2ban, traefik]"
	areaPart   = "areas: [deploy]"
)

func plan(t *testing.T, s State, in FileInput, parts ...string) FilePlan {
	t.Helper()
	p, err := s.FromFile(fileText(t, parts...), in)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func status(p FilePlan, name string) EntryStatus {
	for _, e := range p.Entries {
		if e.Name == name {
			return e.Status
		}
	}
	return "missing"
}

func openSteps(p FilePlan) []Step {
	var out []Step
	for _, o := range p.Open {
		if o.Step != "" {
			out = append(out, o.Step)
		}
	}
	return out
}

func TestFileFreshHostRunsUpToTheMoveOfThePort(t *testing.T) {
	p := plan(t, freshState(), fileInput(), adminPart, sshPart, fwPart, updPart, recipePart, areaPart)
	want := []string{"user.create", "user.set-admin", "user.add-key", "ssh.harden", "user.lock", "ssh.port"}
	if got := actionIDs(p.Actions); !slices.Equal(got, want) {
		t.Fatalf("actions %v, want %v", got, want)
	}
	if p.Wait != WaitPortLogin || !p.Actions[3].FromAdmin || p.Areas != nil || p.NeedPassword || !p.HasPassword {
		t.Fatalf("wait %q, harden %+v, areas %v", p.Wait, p.Actions[3], p.Areas)
	}
	for _, n := range []string{"admin", "ssh", "firewall", "updates", "recipes", "areas"} {
		if status(p, n) != EntryRuns {
			t.Errorf("%s is %s", n, status(p, n))
		}
	}
	if len(p.Open) != 1 || p.Open[0].Entry != "recipes" || p.Open[0].Way == "" {
		t.Fatalf("open %+v: only the proxy without Docker is open", p.Open)
	}
}

func TestFileResumesAfterTheNewPortAndWaitsForTheFirewall(t *testing.T) {
	s := doneRequired(freshState())
	s.Port, s.NewPort, s.OldPort, s.Ports = PortBoth, 40222, 22, []int{22, 40222}
	p := plan(t, s, fileInput(), adminPart, sshPart, fwPart, updPart)
	want := []string{"ssh.port-finish", "firewall.enable"}
	if got := actionIDs(p.Actions); !slices.Equal(got, want) || p.Actions[0].FromPort != 40222 || p.Wait != WaitFirewall {
		t.Fatalf("actions %v wait %q", actionIDs(p.Actions), p.Wait)
	}
	if status(p, "admin") != EntryDone || status(p, "ssh") != EntryRuns {
		t.Fatalf("admin %s, ssh %s", status(p, "admin"), status(p, "ssh"))
	}
}

func TestFileWaitsWhileAMoveOrAFirewallProbeIsOpen(t *testing.T) {
	s := doneRequired(freshState())
	s.Port, s.TrialID, s.Ports = PortTrial, "x", []int{22, 40222}
	p := plan(t, s, fileInput(), sshPart, fwPart, updPart)
	if len(p.Actions) != 0 || p.Wait != WaitPortLogin || len(p.Open) != 2 {
		t.Fatalf("port trial: %v wait %q open %+v", actionIDs(p.Actions), p.Wait, p.Open)
	}
	s = doneRequired(freshState())
	s.Port, s.Ports, s.UFW, s.FirewallTrial = PortMoved, []int{40222}, true, "y"
	p = plan(t, s, fileInput(), sshPart, fwPart, updPart, areaPart)
	if len(p.Actions) != 0 || p.Wait != WaitFirewall || p.Areas != nil {
		t.Fatalf("firewall probe: %v wait %q areas %v", actionIDs(p.Actions), p.Wait, p.Areas)
	}
}

func TestFileRunsTheRestOnAHostWithFirewall(t *testing.T) {
	s := doneRequired(freshState())
	s.Port, s.Ports, s.UFW, s.ContainersOff = PortMoved, []int{40222}, true, true
	in := fileInput()
	in.OpenPorts = []string{"443/tcp"}
	p := plan(t, s, in, adminPart, sshPart, fwPart, updPart, recipePart, areaPart)
	want := []string{"firewall.containers", "updates.auto-setup", "recipe.install", "firewall.open"}
	if got := actionIDs(p.Actions); !slices.Equal(got, want) || p.Wait != WaitNone {
		t.Fatalf("actions %v wait %q", got, p.Wait)
	}
	if o := p.Actions[3]; o.Args[0] != "53" || o.Args[1] != "udp" || o.Args[2] != "dns" {
		t.Fatalf("open %v", o.Args)
	}
	if want := map[string]bool{"deploy": true, "control": false}; fmt.Sprint(p.Areas) != fmt.Sprint(want) {
		t.Fatalf("areas %v", p.Areas)
	}
	if status(p, "ssh") != EntryDone {
		t.Fatalf("ssh is %s", status(p, "ssh"))
	}
}

func TestFileAdminNeedsAPasswordOnlyForANewUser(t *testing.T) {
	noPw := "admin:\n  user: ops\n  keys: [\"KEY\"]"
	p := plan(t, freshState(), fileInput(), noPw, sshPart)
	if !p.NeedPassword || len(p.Actions) != 0 || p.HasPassword || status(p, "admin") != EntryRuns {
		t.Fatalf("%+v", p)
	}
	in := fileInput()
	in.Password = []byte("typed-pw")
	if p = plan(t, freshState(), in, noPw); p.NeedPassword || p.Actions[0].ID != "user.create" {
		t.Fatalf("with a password: %v", actionIDs(p.Actions))
	}
	f := false
	s := freshState()
	s.Users = append(s.Users, hostadmin.User{Name: "ops", UID: 1000, Locked: &f, Expired: &f})
	p = plan(t, s, fileInput(), noPw)
	if p.NeedPassword || !slices.Equal(actionIDs(p.Actions), []string{"user.set-admin", "user.add-key"}) {
		t.Fatalf("existing user: %v", actionIDs(p.Actions))
	}
}

func TestFileAdminThatCannotBeUsedHoldsBackTheHardening(t *testing.T) {
	bad := "admin:\n  user: root\n  keys: [\"KEY\"]\n  password: " + demoPassword
	p := plan(t, freshState(), fileInput(), bad, sshPart)
	if status(p, "admin") != EntryNoFit || slices.ContainsFunc(p.Actions, func(a Action) bool { return a.Step == StepHarden || a.Step == StepRoot }) {
		t.Fatalf("%v", actionIDs(p.Actions))
	}
	if got := openSteps(p); !slices.Contains(got, StepAdmin) || !slices.Contains(got, StepHarden) || !slices.Contains(got, StepRoot) {
		t.Fatalf("open %v", got)
	}
}

func TestFilePortRules(t *testing.T) {
	cases := map[string]struct {
		ssh      string
		suggest  int
		status   EntryStatus
		portAct  bool
		portOpen bool
	}{
		"random":       {"ssh:\n  harden: true\n  port: random", 40222, EntryRuns, true, false},
		"below 1024":   {"ssh:\n  harden: true\n  port: 443", 0, EntryNoFit, false, true},
		"high number":  {"ssh:\n  harden: true\n  port: 50000", 0, EntryRuns, true, false},
		"default":      {"ssh:\n  harden: true\n  port: 22", 0, EntryDone, false, false},
		"absent":       {"ssh:\n  harden: true", 0, EntryDone, false, true},
		"no suggested": {"ssh:\n  harden: true\n  port: random", 0, EntryNoFit, false, true},
	}
	for name, c := range cases {
		in := fileInput()
		in.SuggestPort = c.suggest
		p := plan(t, doneNoPort(), in, c.ssh)
		got := slices.ContainsFunc(p.Actions, func(a Action) bool { return a.ID == "ssh.port" })
		if status(p, "ssh") != c.status || got != c.portAct || slices.Contains(openSteps(p), StepPort) != c.portOpen {
			t.Errorf("%s: status %s, move %t, open %v", name, status(p, "ssh"), got, openSteps(p))
		}
	}
}

// doneNoPort has the required steps done and the port at its default.
func doneNoPort() State { return doneRequired(freshState()) }

func TestFileHardenFalseOrNoSSHLeavesHardeningAndLockOpen(t *testing.T) {
	for name, parts := range map[string][]string{"false": {adminPart, "ssh:\n  harden: false"}, "absent": {adminPart}} {
		p := plan(t, freshState(), fileInput(), parts...)
		if slices.ContainsFunc(p.Actions, func(a Action) bool { return a.Step == StepHarden || a.Step == StepRoot }) {
			t.Errorf("%s: %v", name, actionIDs(p.Actions))
		}
		if got := openSteps(p); !slices.Contains(got, StepHarden) || !slices.Contains(got, StepRoot) {
			t.Errorf("%s: open %v", name, got)
		}
	}
}

func TestFileInvalidEntryIsOpenWhileTheRestRuns(t *testing.T) {
	s := doneRequired(freshState())
	s.Port, s.Ports = PortMoved, []int{40222}
	p := plan(t, s, fileInput(), "updates:\n  automatic: maybe", recipePart, "nothing: 1")
	if status(p, "updates") != EntryNoFit || status(p, "recipes") != EntryRuns || status(p, "nothing") != EntryNoFit {
		t.Fatalf("%+v", p.Entries)
	}
	if !slices.Equal(actionIDs(p.Actions), []string{"recipe.install"}) || !slices.Contains(openSteps(p), StepUpdates) {
		t.Fatalf("actions %v open %+v", actionIDs(p.Actions), p.Open)
	}
	if !slices.ContainsFunc(p.Open, func(o OpenPoint) bool { return o.Entry == "nothing" }) {
		t.Fatalf("an unknown entry is open: %+v", p.Open)
	}
}

func TestFileFirewallAndUpdatesAndRecipesRules(t *testing.T) {
	s := doneRequired(freshState())
	s.Port, s.Ports, s.OtherFirewall = PortMoved, []int{40222}, "nftables"
	p := plan(t, s, fileInput(), fwPart, "updates:\n  automatic: false", "recipes: [traefik]")
	if status(p, "firewall") != EntryElsewhere || p.Open[0].Entry != "firewall" || p.Open[0].Way != "Security > Firewall" {
		t.Fatalf("%+v", p)
	}
	if status(p, "updates") != EntrySkipped || slices.Contains(openSteps(p), StepUpdates) {
		t.Fatalf("updates false is no open point: %+v", p.Open)
	}
	if status(p, "recipes") != EntryElsewhere || !slices.Contains(openSteps(p), StepBans) || len(p.Actions) != 0 {
		t.Fatalf("recipes: %+v actions %v", p.Open, actionIDs(p.Actions))
	}
	// A missing entry leaves its step open.
	p = plan(t, s, fileInput(), sshPart)
	if got := openSteps(p); !slices.Contains(got, StepUpdates) || !slices.Contains(got, StepBans) || !slices.Contains(got, StepAreas) {
		t.Fatalf("open %v", got)
	}
}

func TestFileAreasWrittenOnlyWhenOpen(t *testing.T) {
	s := doneRequired(freshState())
	s.Port, s.Ports, s.AreasOpen = PortMoved, []int{40222}, false
	if p := plan(t, s, fileInput(), areaPart); p.Areas != nil || status(p, "areas") != EntryDone {
		t.Fatalf("done areas: %v %s", p.Areas, status(p, "areas"))
	}
}

func TestFileNeverShowsThePasswordAndChangesNothing(t *testing.T) {
	t.Chdir(t.TempDir())
	in := fileInput()
	badUser := "admin:\n  user: BAD USER\n  keys: [\"KEY\"]\n  password: " + demoPassword
	for _, parts := range [][]string{{adminPart, sshPart, fwPart, updPart, recipePart, areaPart}, {badUser, sshPart}} {
		data := fileText(t, parts...)
		before := string(data)
		p, err := freshState().FromFile(data, in)
		if err != nil || string(data) != before {
			t.Fatalf("err %v, input changed %t", err, string(data) != before)
		}
		var texts []string
		for _, f := range []string{"%v", "%+v", "%#v", "%s"} {
			texts = append(texts, fmt.Sprintf(f, p), fmt.Sprintf(f, p.Actions))
			for _, a := range p.Actions {
				texts = append(texts, fmt.Sprintf(f, a))
			}
		}
		for _, e := range p.Entries {
			texts = append(texts, e.Reason, e.Way)
		}
		for _, o := range p.Open {
			texts = append(texts, o.Reason, o.Way, o.Entry)
		}
		for _, x := range texts {
			if strings.Contains(x, demoPassword) {
				t.Fatalf("the password shows in %q", x)
			}
		}
	}
	if left, _ := os.ReadDir("."); len(left) != 0 {
		t.Fatalf("the plan wrote %v", left)
	}
}

func TestFileThatCannotBeReadIsAnError(t *testing.T) {
	for _, data := range []string{"", "format: 9\n", "- a\n", "format: 1\nadmin: [\n"} {
		if _, err := freshState().FromFile([]byte(data), fileInput()); !errors.Is(err, profile.ErrFormat) {
			t.Errorf("%q: %v", data, err)
		}
	}
}

func actionIDs(acts []Action) []string {
	out := make([]string, len(acts))
	for i, a := range acts {
		out[i] = a.ID
	}
	return out
}

func TestFileWithoutScheduleOrPortListLeavesThoseOpen(t *testing.T) {
	s := doneRequired(freshState())
	s.Port, s.Ports, s.UFW = PortMoved, []int{40222}, true
	in := fileInput()
	in.Days, in.NoPortList = nil, true
	p := plan(t, s, in, fwPart, updPart, recipePart)
	if got := actionIDs(p.Actions); !slices.Equal(got, []string{"recipe.install"}) {
		t.Fatalf("actions %v", got)
	}
	if status(p, "updates") != EntryNoFit || !slices.Contains(openSteps(p), StepUpdates) {
		t.Fatalf("updates %s, open %+v", status(p, "updates"), p.Open)
	}
	if status(p, "firewall") != EntryElsewhere || !slices.ContainsFunc(p.Open, func(o OpenPoint) bool { return o.Entry == "firewall" && o.Way != "" }) {
		t.Fatalf("firewall %s, open %+v", status(p, "firewall"), p.Open)
	}
}
