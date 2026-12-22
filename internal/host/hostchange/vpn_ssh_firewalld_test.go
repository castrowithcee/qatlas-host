package hostchange

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// newSSHZoneFixture is newSSHExtFixture with firewalld leading: SSH on port 2222 is an entry of the zone public.
func newSSHZoneFixture(t *testing.T) (*sshExtFixture, *policyWorld, VPNHost) {
	t.Helper()
	f := newSSHExtFixture(t)
	world, h := firewalldHost(t, f.w, VPNHost{Firewall: f.w.host()})
	reg := NewRegistry()
	if err := RegisterSSHExternalActions(reg, h); err != nil {
		t.Fatal(err)
	}
	f.r.Registry = reg
	return f, world, h
}

var vpnRichRule = richRuleOf(fromRule{CIDR: vpnNet, Port: 2222, Protocol: "tcp"})

func checkZoneSSH(t *testing.T, step string, world *policyWorld, closed bool) {
	t.Helper()
	for l, now := range world.layers {
		z := now.objects["--zone=public"]
		if covers(z["ports"], 2222) == closed || slices.Contains(z["rich rules"], vpnRichRule) != closed {
			t.Errorf("%s: %s configuration %v", step, l, z)
		}
	}
}

func TestSSHUnderFirewalldClosesOpensAndUndoes(t *testing.T) {
	for name, ports := range map[string][]string{"port": {"2222/tcp"}, "range": {"2000-3000/tcp"}} {
		t.Run(name, func(t *testing.T) {
			f, world, h := newSSHZoneFixture(t)
			for _, l := range world.layers {
				l.objects["--zone=public"]["ports"] = slices.Clone(ports)
			}
			before := world.snapshot()
			e := f.apply(t, ActionSSHCloseExternal)
			checkZoneSSH(t, "closed", world, true)
			if e.RevertAt.IsZero() || len(f.orders) != 2 || strings.Contains(e.Sentence, "ufw") ||
				!strings.HasPrefix(e.Commands[0], "firewall-cmd --zone=public '--add-rich-rule=") {
				t.Errorf("%+v", e)
			}
			if st, network := h.SSHExternalState(t.Context()); st != SSHExternalVPN || network != vpnNet {
				t.Errorf("state %q %q", st, network)
			}
			if err := h.refuseWhileSSHViaVPN(t.Context()); err == nil {
				t.Error("the VPN may be taken down")
			}
			open := f.apply(t, ActionSSHOpenExternal)
			checkZoneSSH(t, "open", world, false)
			if !open.RevertAt.IsZero() || !strings.Contains(open.Commands[0], "--add-port=2222/tcp") {
				t.Errorf("%+v", open)
			}
			if err := h.refuseWhileSSHViaVPN(t.Context()); err != nil {
				t.Error(err)
			}
			undoOK(t, f.r, open.ID)
			checkZoneSSH(t, "undo of the opening", world, true)
			undoOK(t, f.r, e.ID)
			if name == "port" {
				assertSame(t, "undo of the closing", world, before)
			} else if got := world.layers[layerRuntime].objects["--zone=public"]["ports"]; !slices.Equal(got, ports) {
				t.Errorf("range after the undo %v", got)
			}
		})
	}
}

func TestSSHUnderFirewalldServiceSSHIsTakenBackAtTheDeadline(t *testing.T) {
	f, world, _ := newSSHZoneFixture(t)
	f.w.sshPorts = []int{22}
	// The running firewall opens SSH with the service only, the permanent configuration with the service and the port.
	world.layers[layerRuntime].objects["--zone=public"]["ports"] = nil
	world.layers[layerRuntime].objects["--zone=public"]["services"] = []string{"cockpit", "ssh"}
	world.layers[layerPermanent].objects["--zone=public"]["ports"] = []string{"22/tcp"}
	world.layers[layerPermanent].objects["--zone=public"]["services"] = []string{"cockpit", "ssh"}
	before := world.snapshot()
	e := f.apply(t, ActionSSHCloseExternal)
	for l, now := range world.layers {
		z := now.objects["--zone=public"]
		if slices.Contains(z["services"], "ssh") || covers(z["ports"], 22) {
			t.Errorf("%s still open: %v", l, z)
		}
	}
	f.r.Now = func() time.Time { return e.RevertAt.Add(time.Second) }
	if _, err := f.r.RevertDue(t.Context(), e.ID); err != nil {
		t.Fatal(err)
	}
	assertSame(t, "deadline", world, before)
}

func TestSSHUnderFirewalldIsConfirmedFromTheVPN(t *testing.T) {
	f, world, _ := newSSHZoneFixture(t)
	e := f.apply(t, ActionSSHCloseExternal)
	if got, err := f.r.Confirm(e.ID, loginAt(e.RevertOrderedAt.Add(time.Minute))); err != nil || got.RevertOpen() {
		t.Fatalf("%+v %v", got, err)
	}
	checkZoneSSH(t, "confirmed", world, true)
}

func TestSSHUnderFirewalldRefusesAnotherWayIn(t *testing.T) {
	for name, c := range map[string]struct {
		object, list, value, want string
	}{
		"rich rule":      {"--zone=public", "rich rules", `rule family="ipv4" port port="2222" protocol="tcp" accept`, "rich rule"},
		"other sender":   {"--zone=public", "rich rules", `rule family="ipv4" source address="192.0.2.0/24" accept`, "rich rule"},
		"protocol":       {"--zone=public", "protocols", "tcp", "protocol tcp"},
		"target":         {"--zone=public", "target", "ACCEPT", "target ACCEPT"},
		"other zone":     {"--zone=work", "ports", "2000-3000/tcp", "zone work"},
		"policy":         {"--policy=demo-in", "ports", "2222/tcp", "policy demo-in"},
		"VPN elsewhere":  {"--zone=work", "sources", vpnNet, "traffic of the VPN"},
		"nothing open":   {"--zone=public", "ports", "", "nothing to close"},
		"forwarded port": {"--zone=public", "forward-ports", "port=80:proto=tcp:toport=2222:toaddr=", "forwarding"},
	} {
		t.Run(name, func(t *testing.T) {
			f, world, _ := newSSHZoneFixture(t)
			for _, l := range world.layers {
				if l.objects[c.object] == nil {
					l.objects[c.object] = map[string][]string{"interfaces": {"eth1"}, "ingress-zones": {"ANY"}, "egress-zones": {"HOST"}}
				}
				if c.value == "" {
					l.objects[c.object][c.list] = nil
				} else {
					l.objects[c.object][c.list] = append(l.objects[c.object][c.list], c.value)
				}
			}
			before := world.snapshot()
			if err := f.refused(ActionSSHCloseExternal, vpnNet); !strings.Contains(err.Error(), c.want) {
				t.Errorf("%v, want %q", err, c.want)
			}
			assertSame(t, "refusal", world, before)
		})
	}
}

func TestSSHUnderFirewalldReadsAZoneThatIsInUseAtRuntimeOnly(t *testing.T) {
	f, world, _ := newSSHZoneFixture(t)
	world.layers[layerRuntime].objects["--zone=work"] = map[string][]string{"interfaces": {"eth1"}}
	world.layers[layerPermanent].objects["--zone=work"] = map[string][]string{"services": {"ssh"}}
	f.w.sshPorts = []int{22}
	world.open(layerRuntime, "22/tcp")
	if err := f.refused(ActionSSHCloseExternal, vpnNet); !strings.Contains(err.Error(), "zone work: the service ssh (permanent") {
		t.Error(err)
	}
}

func TestSSHUnderFirewalldOpenLeavesARuleOfTheAdminAlone(t *testing.T) {
	f, world, _ := newSSHZoneFixture(t)
	world.layers[layerRuntime].objects["--zone=public"]["rich rules"] = []string{vpnRichRule}
	if err := f.refused(ActionSSHOpenExternal, vpnNet); !strings.Contains(err.Error(), "nothing to open") {
		t.Error(err)
	}
}
