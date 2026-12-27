package firstsetup

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

func shippedPlan(t *testing.T, s State, in FileInput, base, role string) FilePlan {
	t.Helper()
	data, err := profile.ShippedSetup(base, role)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.FromFile(data, in)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func openedPorts(p FilePlan) []string {
	var out []string
	for _, a := range p.Actions {
		if a.ID == hostchange.ActionFirewallOpen {
			out = append(out, a.Args[0])
		}
	}
	return out
}

// Turning the firewall on opens the port of SSH itself, so the role's 22 is neither tried before that nor twice.
func TestShippedRoleOpensTheWebPortsAfterTheFirewallAndNeverSSHTwice(t *testing.T) {
	s := doneRequired(freshState())

	// The firewall is off: the run ends at firewall.enable and opens no port yet.
	p := shippedPlan(t, s, fileInput(), "secure-base", "web-host-caddy")
	if p.Wait != WaitFirewall || len(openedPorts(p)) != 0 {
		t.Fatalf("firewall off: wait %q, actions %v", p.Wait, actionIDs(p.Actions))
	}

	// The firewall is on and holds the SSH port that firewall.enable opened: only 80 and 443 follow.
	s.UFW, s.ContainersOff = true, true
	in := fileInput()
	in.OpenPorts = []string{"22/tcp"}
	p = shippedPlan(t, s, in, "secure-base", "web-host-caddy")
	if got := openedPorts(p); !slices.Equal(got, []string{"80", "443"}) {
		t.Fatalf("opened %v", got)
	}

	// Everything open already: nothing is opened again.
	in.OpenPorts = []string{"22/tcp", "80/tcp", "443/tcp"}
	if got := openedPorts(shippedPlan(t, s, in, "secure-base", "web-host-caddy")); len(got) != 0 {
		t.Fatalf("opened %v", got)
	}
}

// SSH on another port is kept open by firewall.enable, so the role's 22 only adds a port and locks nobody out.
func TestShippedRoleKeepsTheMovedSSHPortOpen(t *testing.T) {
	s := doneRequired(freshState())
	s.Port, s.Ports, s.UFW, s.ContainersOff = PortMoved, []int{40222}, true, true
	in := fileInput()
	in.OpenPorts = []string{"40222/tcp"}
	p := shippedPlan(t, s, in, "secure-base", "web-host-traefik")
	if got := openedPorts(p); !slices.Equal(got, []string{"22", "80", "443"}) {
		t.Fatalf("opened %v", got)
	}
	if slices.ContainsFunc(p.Actions, func(a Action) bool { return a.ID == hostchange.ActionFirewallClose || a.ID == hostchange.ActionSSHPort }) {
		t.Fatalf("actions %v", actionIDs(p.Actions))
	}
}

// The base alone turns the firewall on and opens no port beyond that.
func TestShippedBaseAloneOpensNoPort(t *testing.T) {
	s := doneRequired(freshState())
	s.UFW, s.ContainersOff = true, true
	in := fileInput()
	in.OpenPorts = []string{"22/tcp"}
	p := shippedPlan(t, s, in, "secure-base", "")
	if len(openedPorts(p)) != 0 || status(p, "firewall") == EntryNoFit {
		t.Fatalf("actions %v, firewall %s", actionIDs(p.Actions), status(p, "firewall"))
	}
}

// The role for a test server keeps the firewall of the base and what bans addresses.
func TestShippedTestServerInstallsArgusWithItsTools(t *testing.T) {
	p := shippedPlan(t, readyState(), fileInput(), "secure-base", "test-server")
	var got []string
	for _, a := range p.Actions {
		if isRecipeAction(a) {
			got = append(got, a.ID+" "+a.Args[0])
		}
	}
	if !slices.Equal(got, []string{"recipe.install git", "recipe.install make", "recipe.install argus", "recipe.install fail2ban"}) || len(openedPorts(p)) != 0 {
		t.Fatalf("actions %q, ports %v, open %+v", got, openedPorts(p), p.Open)
	}
}
