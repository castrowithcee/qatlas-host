package hostchange

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// firewalldWorld plays firewall-cmd with the zone public: its ports in the running firewall and in the permanent
// configuration, answered as firewall-cmd prints them.
type firewalldWorld struct {
	ports map[string][]string
	// keepNothing accepts changes and keeps none, as when another tool reverts them.
	keepNothing bool
	changes     int
	// ssh are the configurations of the zone with the service ssh, which opens port 22.
	ssh []string
	// policies plays a firewalld with zones, policies and direct rules in place of the zone public alone
	// (vpn_firewalld_test.go).
	policies *policyWorld
}

func (f *firewalldWorld) run(args []string, change bool) ([]byte, error) {
	if f.policies != nil {
		return f.policies.run(args)
	}
	layer := layerRuntime
	if len(args) > 0 && args[0] == "--permanent" {
		layer, args = layerPermanent, args[1:]
	}
	if len(args) == 1 && args[0] == "--get-default-zone" {
		return []byte("public\n"), nil
	}
	if len(args) == 1 && args[0] == "--info-service=ssh" {
		return []byte("ssh\n  ports: 22/tcp\n"), nil
	}
	if len(args) != 2 || args[0] != "--zone=public" {
		return []byte("Error: INVALID_ZONE"), errors.New("exit status 112")
	}
	if args[1] == "--list-ports" {
		return []byte(strings.Join(f.ports[layer], " ") + "\n"), nil
	}
	if args[1] == "--list-services" {
		if slices.Contains(f.ssh, layer) {
			return []byte("cockpit ssh\n"), nil
		}
		return []byte("cockpit\n"), nil
	}
	if !change {
		return nil, errors.New("exit status 2")
	}
	f.changes++
	if f.keepNothing {
		return nil, nil
	}
	f.change(layer, args[1])
	return nil, nil
}

// change does what the option asks in one configuration of the zone.
func (f *firewalldWorld) change(layer, option string) {
	switch option {
	case "--remove-service=ssh":
		f.ssh = slices.DeleteFunc(f.ssh, func(l string) bool { return l == layer })
	case "--add-service=ssh":
		f.ssh = append(f.ssh, layer)
	}
	// firewalld takes a port inside a range without adding it.
	if p, ok := strings.CutPrefix(option, "--add-port="); ok && !slices.Contains(f.ports[layer], p) && !inRange(f.ports[layer], p) {
		f.ports[layer] = append(f.ports[layer], p)
	}
	if p, ok := strings.CutPrefix(option, "--remove-port="); ok {
		f.ports[layer] = slices.DeleteFunc(f.ports[layer], func(q string) bool { return q == p })
	}
}

// newFirewalldFixture is a host that firewalld leads, with the SSH port 2222 open in both configurations.
func newFirewalldFixture(t *testing.T) (*fwWorld, *Runner) {
	t.Helper()
	w, r := newReasonFixture(t, "firewalld")
	w.firewalld.ports = map[string][]string{layerRuntime: {"2222/tcp"}, layerPermanent: {"2222/tcp"}}
	return w, r
}

func (w *fwWorld) firewallCmds() []string {
	var out []string
	for _, c := range w.calls {
		if strings.HasPrefix(c, hostfirewall.FirewallCmd) {
			out = append(out, c)
		}
	}
	return out
}

func TestFirewalldOpenChangesBothConfigurationsAndKeepsTheReason(t *testing.T) {
	w, r := newFirewalldFixture(t)
	plan, err := r.Registry.Preview(ActionFirewallOpen, []string{"8080", "tcp", "it's a demo; rm -rf /"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.Sentence, "firewalld") || !strings.Contains(plan.Sentence, hostfirewall.ReasonsFile) ||
		!strings.Contains(plan.Commands[0].Display(), zonePlaceholder) {
		t.Errorf("preview %q %v", plan.Sentence, plan.Commands)
	}
	res, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"8080", "tcp", "web server of the demo shop"}, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	want := []string{"firewall-cmd --zone=public --add-port=8080/tcp", "firewall-cmd --permanent --zone=public --add-port=8080/tcp"}
	if got := w.firewallCmds(); !slices.Equal(got, want) {
		t.Errorf("commands %q, want %q", got, want)
	}
	if got := w.reasons(t); len(got) != 1 || got[0] != (hostfirewall.PortReason{Port: 8080, Protocol: "tcp", Reason: "web server of the demo shop"}) {
		t.Errorf("reasons %+v", got)
	}
	if got := w.list(t); len(got) != 2 || got[1] != (hostfirewall.OpenPort{Port: 8080, Protocol: "tcp", Reason: "web server of the demo shop"}) {
		t.Errorf("list %+v", got)
	}
}

func TestFirewalldRefusesAPortOpenInBothConfigurations(t *testing.T) {
	w, r := newFirewalldFixture(t)
	var ref *RefusedError
	if _, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"2222", "tcp", "again"}, nil); !errors.As(err, &ref) || !strings.Contains(ref.Msg, "already open") {
		t.Errorf("got %v, want a refusal", err)
	}
	if w.firewalld.changes != 0 {
		t.Error("firewalld must not be changed")
	}
}

func TestFirewalldUndoTakesBackExactlyWhatTheOpeningChanged(t *testing.T) {
	w, r := newFirewalldFixture(t)
	// Port 8080 is in the permanent configuration only, with a reason given before.
	w.firewalld.ports[layerPermanent] = append(w.firewalld.ports[layerPermanent], "8080/tcp")
	if err := os.WriteFile(w.path(hostfirewall.ReasonsFile), hostfirewall.ReasonsFileContent([]hostfirewall.PortReason{{Port: 8080, Protocol: "tcp", Reason: "old demo"}}), 0o640); err != nil {
		t.Fatal(err)
	}
	res, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"8080", "tcp", "new demo"}, nil)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if got := w.firewallCmds(); !slices.Equal(got, []string{"firewall-cmd --zone=public --add-port=8080/tcp"}) {
		t.Errorf("the opening must change the running firewall only: %q", got)
	}
	w.calls = nil
	u, err := r.Undo(t.Context(), res.Entry.ID)
	if err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	if got := w.firewallCmds(); !slices.Equal(got, []string{"firewall-cmd --zone=public --remove-port=8080/tcp"}) {
		t.Errorf("the undo must change the running firewall only: %q", got)
	}
	if !slices.Contains(w.firewalld.ports[layerPermanent], "8080/tcp") || slices.Contains(w.firewalld.ports[layerRuntime], "8080/tcp") {
		t.Errorf("ports %v", w.firewalld.ports)
	}
	if got := w.reasons(t); len(got) != 1 || got[0].Reason != "old demo" {
		t.Errorf("the reason before must come back: %+v", got)
	}
	if got := w.list(t); len(got) != 1 || got[0].Port != 2222 {
		t.Errorf("list %+v", got)
	}
}

func TestFirewalldCloseAndItsUndo(t *testing.T) {
	w, r := newFirewalldFixture(t)
	if _, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"8080", "tcp", "demo shop"}, nil); err != nil {
		t.Fatal(err)
	}
	w.calls = nil
	res, err := r.Apply(t.Context(), ActionFirewallClose, []string{"8080", "tcp"}, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	want := []string{"firewall-cmd --zone=public --remove-port=8080/tcp", "firewall-cmd --permanent --zone=public --remove-port=8080/tcp"}
	if got := w.firewallCmds(); !slices.Equal(got, want) {
		t.Errorf("commands %q, want %q", got, want)
	}
	if got := w.reasons(t); len(got) != 0 {
		t.Errorf("the reason must go with the port: %+v", got)
	}
	w.calls = nil
	if u, err := r.Undo(t.Context(), res.Entry.ID); err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	want = []string{"firewall-cmd --zone=public --add-port=8080/tcp", "firewall-cmd --permanent --zone=public --add-port=8080/tcp"}
	if got := w.firewallCmds(); !slices.Equal(got, want) {
		t.Errorf("undo commands %q, want %q", got, want)
	}
	if got := w.list(t); len(got) != 2 || got[1].Reason != "demo shop" {
		t.Errorf("list %+v", got)
	}
}

func TestFirewalldRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		action string
		args   []string
		want   string
	}{
		"ssh port":         {ActionFirewallClose, []string{"2222", "tcp"}, "SSH"},
		"nothing to close": {ActionFirewallClose, []string{"22", "tcp"}, "service of the zone"},
		"one network":      {ActionFirewallOpenFrom, []string{"10.20.30.0/24", "8080", "tcp", "demo"}, "firewalld leads"},
		"containers":       {ActionFirewallContainers, nil, "Docker does not run"},
	} {
		t.Run(name, func(t *testing.T) {
			w, r := newFirewalldFixture(t)
			if err := RegisterFirewallFromActions(r.Registry, w.host()); err != nil {
				t.Fatal(err)
			}
			var ref *RefusedError
			if _, err := r.Apply(t.Context(), tc.action, tc.args, nil); !errors.As(err, &ref) || !strings.Contains(ref.Msg, tc.want) {
				t.Fatalf("got %v, want a refusal with %q", err, tc.want)
			}
			if w.firewalld.changes != 0 || len(w.calls) != 0 {
				t.Errorf("nothing may run: %v", w.calls)
			}
		})
	}
}

func TestFirewalldRefusesADamagedReasonsFile(t *testing.T) {
	w, r := newFirewalldFixture(t)
	if err := os.WriteFile(w.path(hostfirewall.ReasonsFile), []byte(`{"format": 2}`), 0o640); err != nil {
		t.Fatal(err)
	}
	var ref *RefusedError
	if _, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"8080", "tcp", "demo"}, nil); !errors.As(err, &ref) {
		t.Fatalf("got %v, want a refusal", err)
	}
	if w.firewalld.changes != 0 {
		t.Error("firewalld must not be changed")
	}
}

func TestFirewalldFailedCheckRestores(t *testing.T) {
	w, r := newFirewalldFixture(t)
	w.firewalld.keepNothing = true
	res, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"8080", "tcp", "demo"}, nil)
	if err != nil || res.Entry.Result != ResultRestored {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	for _, f := range []string{hostfirewall.PortsFile, hostfirewall.ReasonsFile} {
		if _, err := os.Stat(w.path(f)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s must be removed again: %v", f, err)
		}
	}
	if !slices.Contains(w.calls, "firewall-cmd --permanent --zone=public --remove-port=8080/tcp") {
		t.Errorf("the restore must close the port in both configurations: %v", w.calls)
	}
}

func TestFirewallInverseRefusesAnUnusableStateOfFirewalld(t *testing.T) {
	w, _ := newFirewalldFixture(t)
	h := w.host()
	base := firewallState{Port: 8080, Protocol: "tcp", File: fileState{Path: h.listPath()}, Firewall: fwFirewalld,
		firewalldState: firewalldState{Zone: "public", Layers: []string{layerRuntime}}}
	for name, change := range map[string]func(*firewallState){
		"option as zone":     func(s *firewallState) { s.Zone = "--permanent" },
		"no layer":           func(s *firewallState) { s.Layers = nil },
		"unknown layer":      func(s *firewallState) { s.Layers = []string{"both"} },
		"twice":              func(s *firewallState) { s.Layers = []string{layerRuntime, layerRuntime} },
		"other firewall":     func(s *firewallState) { s.Firewall = "nftables" },
		"zone for ufw":       func(s *firewallState) { s.Firewall = fwUFW },
		"other reasons file": func(s *firewallState) { s.Reasons = &fileState{Path: w.path("etc/passwd")} },
	} {
		st := base
		change(&st)
		prev, _ := json.Marshal(st)
		if _, err := h.inverse(true)(prev); err == nil {
			t.Errorf("%s: the state must be refused", name)
		}
	}
	// A journal from before firewalld names no firewall: it is ufw.
	prev, _ := json.Marshal(firewallState{Port: 8080, Protocol: "tcp", File: fileState{Path: h.listPath()}})
	p, err := h.inverse(true)(prev)
	if err != nil || p.Commands[0].Display() != "ufw --force delete allow 8080/tcp" {
		t.Errorf("%v %v", err, p.Commands)
	}
}

// The registry of the interfaces plans the firewall actions on the host it is given and nothing else, so the preview
// names the commands of the firewall that leads that host.
func TestFirewallPreviewOfTheRegistryFollowsTheGivenHost(t *testing.T) {
	for kind, want := range map[string][]string{
		"firewalld": {"firewall-cmd '--zone=<default-zone>' --add-port=8080/tcp", "firewall-cmd --permanent '--zone=<default-zone>' --add-port=8080/tcp",
			"firewall-cmd '--zone=<default-zone>' --remove-port=8080/tcp", "firewall-cmd --permanent '--zone=<default-zone>' --remove-port=8080/tcp"},
		"ufw": {"ufw allow 8080/tcp comment 'demo web'", "ufw --force delete allow 8080/tcp"},
	} {
		w, _ := newFirewallFixture(t, kind)
		r := DefaultWithFirewall(w.host())
		var got []string
		for id, args := range map[string][]string{ActionFirewallOpen: {"8080", "tcp", "demo web"}, ActionFirewallClose: {"8080", "tcp"}} {
			plan, err := r.Preview(id, args)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range plan.Commands {
				if !c.Builtin {
					got = append(got, c.Display())
				}
			}
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s: preview commands %q, want %q", kind, got, want)
		}
	}
}

func TestFirewalldCloseRemovesTheServiceOfSSHOnceSSHMoved(t *testing.T) {
	w, r := newFirewalldFixture(t)
	w.firewalld.ssh = []string{layerRuntime, layerPermanent}
	res, err := r.Apply(t.Context(), ActionFirewallClose, []string{"22", "tcp"}, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if got := w.firewallCmds(); !slices.Equal(got, []string{"firewall-cmd --zone=public --remove-service=ssh", "firewall-cmd --permanent --zone=public --remove-service=ssh"}) {
		t.Errorf("commands %q", got)
	}
	if got := w.list(t); len(got) != 1 || got[0].Port != 2222 {
		t.Errorf("list %+v", got)
	}
	w.calls = nil
	if u, err := r.Undo(t.Context(), res.Entry.ID); err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	if len(w.firewalld.ssh) != 2 {
		t.Errorf("the service is not back: %q", w.firewallCmds())
	}
	if got := w.list(t); len(got) != 1 {
		t.Errorf("the undo lists a port that a service opens: %+v", got)
	}
}
