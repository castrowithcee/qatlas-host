package firstsetup

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// world is an invented host: account files and homes below a temporary directory.
type world struct {
	t       *testing.T
	dir     string
	passwd  []string
	group   map[string][]string
	shadow  map[string]string
	expire  map[string]string
	ssh     string
	entries []hostchange.Entry
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, dir: t.TempDir(), group: map[string][]string{"sudo": nil, "qhost": nil},
		shadow: map[string]string{}, expire: map[string]string{}, ssh: "port 22\npasswordauthentication yes\nkbdinteractiveauthentication yes\npermitrootlogin yes\npubkeyauthentication yes\n"}
	w.passwd = []string{"root:x:0:0::/root:/bin/bash"}
	w.shadow["root"] = "$6$demo-root"
	return w
}

func demoKey(t *testing.T, comment string) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(string(ssh.MarshalAuthorizedKey(k)), "\n") + " " + comment
}

// user adds a regular account; hash is its shadow hash and keys its authorized_keys lines.
func (w *world) user(name string, uid int, hash string, keys []string, groups ...string) {
	w.t.Helper()
	home := filepath.Join(w.dir, "home", name)
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		w.t.Fatal(err)
	}
	if len(keys) > 0 {
		if err := os.WriteFile(filepath.Join(home, ".ssh", "authorized_keys"), []byte(strings.Join(keys, "\n")+"\n"), 0o600); err != nil {
			w.t.Fatal(err)
		}
	}
	w.passwd = append(w.passwd, fmt.Sprintf("%s:x:%d:%d::%s:/bin/bash", name, uid, uid, home))
	w.shadow[name] = hash
	for _, g := range groups {
		w.group[g] = append(w.group[g], name)
	}
}

func (w *world) host() Host {
	w.t.Helper()
	h := hostadmin.NewHost(true)
	h.PasswdPath, h.GroupPath, h.ShadowPath = filepath.Join(w.dir, "passwd"), filepath.Join(w.dir, "group"), filepath.Join(w.dir, "shadow")
	var gr, sh strings.Builder
	gid := 27
	for _, g := range []string{"sudo", "qhost"} {
		fmt.Fprintf(&gr, "%s:x:%d:%s\n", g, gid, strings.Join(w.group[g], ","))
		gid += 963
	}
	gr.WriteString("root:x:0:\n")
	for name, hash := range w.shadow {
		fmt.Fprintf(&sh, "%s:%s:19000:0:99999:7::%s:\n", name, hash, w.expire[name])
	}
	for path, data := range map[string]string{h.PasswdPath: strings.Join(w.passwd, "\n") + "\n", h.GroupPath: gr.String(), h.ShadowPath: sh.String()} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			w.t.Fatal(err)
		}
	}
	return Host{
		Accounts: h, Root: w.dir,
		SSH: func(context.Context) (hostadmin.SSHEffective, error) {
			return hostadmin.ParseSSHEffective([]byte(w.ssh)), nil
		},
		Changes: func() ([]hostchange.Entry, error) { return w.entries, nil },
	}
}

func (w *world) detect() State {
	w.t.Helper()
	s, err := w.host().Detect(context.Background())
	if err != nil {
		w.t.Fatal(err)
	}
	return s
}

const hardened = "passwordauthentication no\nkbdinteractiveauthentication no\npermitrootlogin no\npubkeyauthentication yes\n"

func TestFreshHostHasEveryRequiredStepOpen(t *testing.T) {
	s := newWorld(t).detect()
	if s.Complete() || s.Done(StepAdmin) || s.Done(StepHarden) || s.Done(StepRoot) || s.Done(StepPort) {
		t.Fatalf("%+v", s)
	}
	if next, ok := s.Next(); !ok || next != StepAdmin {
		t.Fatalf("next %q %v", next, ok)
	}
}

func TestSetUpHostReportsEveryRequiredStepDone(t *testing.T) {
	w := newWorld(t)
	w.user("demo-admin", 1000, "$6$demo-a", []string{demoKey(t, "demo")}, "sudo", "qhost")
	w.shadow["root"] = "!$6$demo-root"
	w.ssh = "port 22\n" + hardened
	s := w.detect()
	if !s.Complete() || s.Admin != "demo-admin" || s.Done(StepPort) {
		t.Fatalf("%+v", s)
	}
	if _, ok := s.Next(); ok {
		t.Error("a next step is left")
	}
	acts, err := s.Plan(Input{})
	if err != nil || len(acts) != 0 {
		t.Fatalf("%v %v", acts, err)
	}
}

func TestAdminIsNotCompleteWithoutGroupPasswordOrKey(t *testing.T) {
	key := []string{demoKey(t, "demo")}
	for name, setup := range map[string]func(*world){
		"no sudo":     func(w *world) { w.user("demo-a", 1000, "$6$x", key) },
		"no password": func(w *world) { w.user("demo-a", 1000, "!", key, "sudo") },
		"no key":      func(w *world) { w.user("demo-a", 1000, "$6$x", nil, "sudo") },
		"ended":       func(w *world) { w.user("demo-a", 1000, "$6$x", key, "sudo"); w.expire["demo-a"] = "1" },
	} {
		w := newWorld(t)
		setup(w)
		if s := w.detect(); s.Done(StepAdmin) {
			t.Errorf("%s counts as admin: %+v", name, s)
		}
	}
}

func TestRootLockedCountsAKeyOnlyRoot(t *testing.T) {
	w := newWorld(t)
	w.shadow["root"] = "*"
	if !w.detect().RootLocked {
		t.Error("a root without a password is locked")
	}
}

func TestPortPhases(t *testing.T) {
	apply := hostchange.Entry{Action: hostchange.ActionSSHPort, Args: []string{"24680"}, Result: hostchange.ResultApplied}
	open := apply
	open.RevertAt = time.Now().Add(time.Hour)
	for name, tc := range map[string]struct {
		ssh     string
		entries []hostchange.Entry
		phase   PortPhase
		newPort int
	}{
		"default":    {"port 22\n", nil, PortDefault, 0},
		"moved":      {"port 24680\n", nil, PortMoved, 0},
		"trial":      {"port 22\nport 24680\n", []hostchange.Entry{open}, PortTrial, 24680},
		"confirmed":  {"port 22\nport 24680\n", []hostchange.Entry{apply}, PortBoth, 24680},
		"no journal": {"port 24680\nport 22\n", nil, PortBoth, 24680},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.ssh, w.entries = tc.ssh+hardened, tc.entries
			s := w.detect()
			if s.Port != tc.phase || s.NewPort != tc.newPort || (tc.newPort != 0 && s.OldPort != 22) || s.Done(StepPort) != (tc.phase == PortMoved) {
				t.Fatalf("%+v", s)
			}
		})
	}
}

func ids(acts []Action) []string {
	var out []string
	for _, a := range acts {
		out = append(out, a.ID+" "+strings.Join(a.Args, " "))
	}
	return out
}

func TestPlanOfAFreshHost(t *testing.T) {
	s := newWorld(t).detect()
	k1, k2 := demoKey(t, "one"), demoKey(t, "two")
	acts, err := s.Plan(Input{Admin: "demo-admin", Password: []byte("demo-pass"), Keys: []string{k1, k2}})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"user.create demo-admin", "user.set-admin demo-admin on", "user.add-key demo-admin", "user.add-key demo-admin", "ssh.harden ", "user.lock root"}
	if got := ids(acts); !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
	if !strings.Contains(string(acts[0].Secret), "demo-pass") || string(acts[2].Secret) != k1 {
		t.Errorf("secrets %q %q", acts[0].Secret, acts[2].Secret)
	}
	for _, a := range acts {
		if a.FromAdmin != (a.ID == "ssh.harden") {
			t.Errorf("%s FromAdmin %v", a.ID, a.FromAdmin)
		}
	}
	// Every action is a valid plan of the register.
	r := hostchange.Default()
	for _, a := range acts {
		if _, err := r.Preview(a.ID, a.Args); err != nil && a.Secret == nil {
			t.Errorf("%s: %v", a.ID, err)
		}
	}
}

func TestPlanResumesInTheSessionOfTheAdmin(t *testing.T) {
	w := newWorld(t)
	w.user("demo-admin", 1000, "$6$demo-a", []string{demoKey(t, "demo")}, "sudo", "qhost")
	acts, err := w.detect().Plan(Input{})
	if err != nil || !slices.Equal(ids(acts), []string{"ssh.harden ", "user.lock root"}) {
		t.Fatalf("%v %v", ids(acts), err)
	}
}

func TestPlanCompletesAPartialAdmin(t *testing.T) {
	w := newWorld(t)
	w.user("demo-admin", 1000, "$6$demo-a", nil)
	key := demoKey(t, "demo")
	acts, err := w.detect().Plan(Input{Admin: "demo-admin", Keys: []string{key}})
	if err != nil || !slices.Equal(ids(acts)[:2], []string{"user.set-admin demo-admin on", "user.add-key demo-admin"}) {
		t.Fatalf("%v %v", ids(acts), err)
	}
}

func TestPlanRefusals(t *testing.T) {
	key := demoKey(t, "demo")
	w := newWorld(t)
	w.user("demo-locked", 1000, "!$6$x", nil)
	s := w.detect()
	for name, tc := range map[string]struct {
		in     Input
		reason string
	}{
		"no name":      {Input{Password: []byte("p"), Keys: []string{key}}, "name"},
		"no password":  {Input{Admin: "demo-admin", Keys: []string{key}}, "password"},
		"no key":       {Input{Admin: "demo-admin", Password: []byte("p")}, "key"},
		"bad key":      {Input{Admin: "demo-admin", Password: []byte("p"), Keys: []string{"nonsense"}}, "public key"},
		"root":         {Input{Admin: "root", Keys: []string{key}}, "cannot be the administrator"},
		"locked user":  {Input{Admin: "demo-locked", Keys: []string{key}}, "no usable password"},
		"port too low": {Input{Admin: "demo-admin", Password: []byte("p"), Keys: []string{key}, Port: 80}, "port"},
	} {
		if _, err := s.Plan(tc.in); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPortActions(t *testing.T) {
	done := State{Admin: "demo-admin", Hardened: true, RootLocked: true}
	for name, tc := range map[string]struct {
		s    State
		port int
		want []string
		from int
	}{
		"not wanted": {State{Port: PortDefault}, 0, nil, 0},
		"start":      {State{Port: PortDefault}, 24680, []string{"ssh.port 24680"}, 0},
		"start ufw":  {State{Port: PortDefault, UFW: true}, 24680, []string{"firewall.open 24680 tcp SSH server", "ssh.port 24680"}, 0},
		"trial":      {State{Port: PortTrial, NewPort: 24680, OldPort: 22}, 24680, nil, 0},
		"finish":     {State{Port: PortBoth, NewPort: 24680, OldPort: 22}, 0, []string{"ssh.port-finish 24680"}, 24680},
		"finish ufw": {State{Port: PortBoth, NewPort: 24680, OldPort: 22, UFW: true}, 0, []string{"ssh.port-finish 24680", "firewall.close 22 tcp"}, 24680},
		"moved":      {State{Port: PortMoved}, 24680, nil, 0},
	} {
		t.Run(name, func(t *testing.T) {
			s := tc.s
			s.Admin, s.Hardened, s.RootLocked = done.Admin, true, true
			acts, err := s.Plan(Input{Port: tc.port})
			if err != nil || !slices.Equal(ids(acts), tc.want) {
				t.Fatalf("%q %v", ids(acts), err)
			}
			if len(acts) > 0 && acts[0].FromPort != tc.from {
				t.Errorf("FromPort %d", acts[0].FromPort)
			}
		})
	}
}

func TestSuggestPortStaysInRangeAndSkipsTakenPorts(t *testing.T) {
	seen := map[int]bool{}
	taken := func(p int) bool { return p%2 == 0 }
	for range 500 {
		p := SuggestPort(taken)
		if p < suggestLow || p > suggestHigh || p%2 == 0 || slices.Contains(commonAlternatives, p) {
			t.Fatalf("port %d", p)
		}
		seen[p] = true
	}
	if len(seen) < 100 {
		t.Errorf("only %d different ports in 500 draws", len(seen))
	}
}

func TestRandomPassword(t *testing.T) {
	a, err := RandomPassword()
	b, _ := RandomPassword()
	if err != nil || len(a) != 20 || a == b || strings.ContainsAny(a, "lIO01") {
		t.Fatalf("%q %q %v", a, b, err)
	}
	if len(passwordAlphabet) != 26+26+8-3 {
		t.Errorf("alphabet %q", passwordAlphabet)
	}
}
