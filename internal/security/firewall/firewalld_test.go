package firewall

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// firewalldHost is a host that firewalld leads, with the default zone public: ssh as a service, port 80 and the
// unused port 9090 opened by qhost, 5432 for one network and 8080 dropped for one address.
func firewalldHost(root bool) *fake {
	f := &fake{files: baseFiles(), root: root, out: map[string]string{
		"systemctl is-active firewalld":           "active\n",
		"firewall-cmd --get-default-zone":         "public\n",
		"firewall-cmd --zone=public --list-ports": "80/tcp 9090/udp 6000-6010/tcp\n",
		"firewall-cmd --zone=public --list-all": `public (active)
  target: default
  icmp-block-inversion: no
  interfaces: eth0
  sources: 
  services: dhcpv6-client ssh
  ports: 80/tcp 9090/udp 6000-6010/tcp
  protocols: 
  forward: yes
  masquerade: no
  forward-ports: 
  source-ports: 
  icmp-blocks: 
  rich rules: 
	rule family="ipv4" source address="192.0.2.0/24" port port="5432" protocol="tcp" accept
	rule family="ipv4" source address="198.51.100.7" port port="8080" protocol="tcp" drop
	rule family="ipv4" source address="198.51.100.0/24" service name="ssh" log prefix="ssh" level="info"
`,
		"firewall-cmd --info-service=ssh":           "ssh\n  ports: 22/tcp\n  protocols: \n  includes: \n",
		"firewall-cmd --info-service=dhcpv6-client": "dhcpv6-client\n  ports: 546/udp\n  protocols: \n  includes: \n",
	}}
	f.files["etc/qhost/port-reasons.json"] = &fstest.MapFile{Data: []byte(
		`{"format": 1, "reasons": [{"port": 80, "protocol": "tcp", "reason": "demo web"}, {"port": 9090, "protocol": "udp", "reason": "demo metrics"}]}`)}
	return f
}

func TestFirewalldIsLedAndItsDefaultZoneJudgesThePorts(t *testing.T) {
	r := Read(t.Context(), firewalldHost(true).env(), nil)
	if r.Kind != KindFirewalld || r.Control != ControlCanLead || r.Rules != RulesRead {
		t.Fatalf("report %+v", r)
	}
	for _, c := range []struct {
		addr  string
		port  int
		reach Reach
		why   string
	}{
		{"0.0.0.0", 22, ReachOpen, ""},
		{"::", 22, ReachOpen, ""},
		{"0.0.0.0", 80, ReachOpen, "demo web"},
		{"0.0.0.0", 5432, ReachLimited, ""},
		{"192.0.2.10", 8080, ReachBlocked, ""},
	} {
		if p := find(t, r, "tcp", c.addr, c.port); p.Reach != c.reach || p.Reason != c.why {
			t.Errorf("%s:%d: %+v, want %s %q", c.addr, c.port, p, c.reach, c.why)
		}
	}
	if p := find(t, r, "udp", "any", 9090); p.Origin != OriginFirewall || p.Reach != ReachOpen || p.Reason != "demo metrics" || p.ReachNote != "firewalld opens it, nothing listens on it" {
		t.Errorf("open-only port %+v", p)
	}
}

func TestFirewalldWithoutRootShowsTheKeptReasons(t *testing.T) {
	r := Read(t.Context(), firewalldHost(false).env(), nil)
	if r.Control != ControlCanLead || r.Rules != RulesNeedRoot {
		t.Fatalf("report %+v", r)
	}
	if p := find(t, r, "tcp", "0.0.0.0", 80); p.Reach != ReachUnknown || p.Reason != "demo web" {
		t.Errorf("%+v", p)
	}
	for _, p := range r.Ports {
		if p.Origin == OriginFirewall {
			t.Errorf("open-only port without root: %+v", p)
		}
	}
}

func TestFirewalldTargetAcceptAndUnreadableServices(t *testing.T) {
	f := firewalldHost(true)
	f.out["firewall-cmd --zone=public --list-all"] = "public\n  target: ACCEPT\n  services: cockpit\n  ports: \n  rich rules: \n"
	r := Read(t.Context(), f.env(), nil)
	// The service cockpit cannot be read, so it might decide every port.
	if p := find(t, r, "tcp", "0.0.0.0", 80); p.Reach != ReachUnknown {
		t.Errorf("%+v", p)
	}
	delete(f.out, "firewall-cmd --zone=public --list-all")
	if r := Read(t.Context(), f.env(), nil); r.Rules != RulesFailed {
		t.Errorf("rules %v", r.Rules)
	}
}

func TestFirewalldRichRules(t *testing.T) {
	svc := map[string][]rule{"ssh": {{proto: "tcp", ports: []portRange{{22, 22}}, accept: true}}}
	for r, want := range map[string]struct {
		family string
		accept bool
		ok     bool
		rule   rule
	}{
		`rule family="ipv6" source address="2001:db8::/32" service name="ssh" accept`:    {"ipv6", true, true, rule{proto: "tcp", ports: []portRange{{22, 22}}, accept: true, scoped: true}},
		`rule port port="7000-7010" protocol="udp" reject`:                               {"", false, true, rule{proto: "udp", ports: []portRange{{7000, 7010}}}},
		`rule family="ipv4" forward-port port="80" protocol="tcp" to-port="8080" accept`: {"ipv4", true, true, rule{accept: true, unclear: true}},
		`rule family="ipv4" source address="192.0.2.1" accept`:                           {"ipv4", true, true, rule{accept: true, scoped: true}},
		`rule icmp-block name="echo-request" reject`:                                     {ok: false},
		`rule service name="ssh" log`:                                                    {ok: false},
	} {
		rules, family, accept, ok := richRule(r, svc)
		if ok != want.ok || !ok {
			if ok != want.ok {
				t.Errorf("%s: ok %v", r, ok)
			}
			continue
		}
		if family != want.family || accept != want.accept || len(rules) != 1 || rules[0].proto != want.rule.proto ||
			rules[0].accept != want.rule.accept || rules[0].scoped != want.rule.scoped || rules[0].unclear != want.rule.unclear ||
			len(rules[0].ports) != len(want.rule.ports) {
			t.Errorf("%s: %+v %s %v", r, rules, family, accept)
		}
	}
}

// containersHost is a firewalld host with Docker and the unit of the firewall for containers set up as the state
// says: "" is no unit, "foreign" one of another content, "inactive" one systemd does not run, "on" one that runs with
// the ports 8080/tcp released.
func containersHost(root bool, state string) *fake {
	f := firewalldHost(root)
	f.files["etc/docker/daemon.json"] = &fstest.MapFile{Data: []byte("{}")}
	unit := "etc/systemd/system/" + hostfirewall.ContainerUnit
	switch state {
	case "foreign":
		f.files[unit] = &fstest.MapFile{Data: []byte("[Unit]\nDescription=other\n")}
	case "inactive", "on":
		f.files[unit] = &fstest.MapFile{Data: []byte(hostfirewall.ContainerUnitContent)}
		f.files["etc/qhost/firewall-containers.nft"] = &fstest.MapFile{Data: hostfirewall.ContainerTableContent([]hostfirewall.OpenPort{{Port: 8080, Protocol: "tcp"}})}
		f.out["systemctl is-active "+hostfirewall.ContainerUnit] = map[string]string{"on": "active\n", "inactive": "failed\n"}[state]
		f.out["nft list tables"] = "table inet qhost\n"
	}
	return f
}

func TestFirewalldContainersNotSetUpOrForeignLetDockerPass(t *testing.T) {
	for _, tc := range []struct{ state, want, note string }{
		{"", ContainersOff, "past firewalld"},
		{"foreign", ContainersForeign, "did not write"},
	} {
		for _, root := range []bool{true, false} {
			r := Read(t.Context(), containersHost(root, tc.state).env(), web())
			if r.ContainerFirewall != tc.want {
				t.Errorf("%q root %v: container firewall %q", tc.state, root, r.ContainerFirewall)
			}
			if p := find(t, r, "tcp", "0.0.0.0", 8080); !strings.Contains(p.ReachNote, tc.note) {
				t.Errorf("%q root %v: %+v", tc.state, root, p)
			}
			if p := find(t, r, "tcp", "127.0.0.1", 15432); p.Reach != ReachLocal {
				t.Errorf("%q root %v: loopback %+v", tc.state, root, p)
			}
			if slices.ContainsFunc(r.Items, func(n Note) bool { return n.Code == NoteContainersInactive }) {
				t.Errorf("%q root %v: notes %v", tc.state, root, r.Items)
			}
		}
	}
}

func TestFirewalldContainersOnFiltersByTheReleasedPorts(t *testing.T) {
	for _, root := range []bool{true, false} {
		f := containersHost(root, "on")
		f.files["etc/qhost/firewall-containers.nft"] = &fstest.MapFile{Data: hostfirewall.ContainerTableContent([]hostfirewall.OpenPort{{Port: 8080, Protocol: "tcp"}})}
		r := Read(t.Context(), f.env(), web())
		if r.ContainerFirewall != ContainersOn {
			t.Fatalf("root %v: container firewall %q", root, r.ContainerFirewall)
		}
		if p := find(t, r, "tcp", "0.0.0.0", 8080); p.Reach != ReachOpen || !strings.Contains(p.ReachNote, "lets it through") {
			t.Errorf("root %v: released %+v", root, p)
		}
		f.files["etc/qhost/firewall-containers.nft"] = &fstest.MapFile{Data: hostfirewall.ContainerTableContent(nil)}
		if p := find(t, Read(t.Context(), f.env(), web()), "tcp", "0.0.0.0", 8080); p.Reach != ReachBlocked {
			t.Errorf("root %v: not released %+v", root, p)
		}
		delete(f.files, "etc/qhost/firewall-containers.nft")
		if p := find(t, Read(t.Context(), f.env(), web()), "tcp", "0.0.0.0", 8080); p.Reach != ReachUnknown {
			t.Errorf("root %v: unreadable file %+v", root, p)
		}
	}
}

func TestFirewalldContainersSetUpButNotLoadedIsAFinding(t *testing.T) {
	// Without root systemd tells it; with root nft does as well, when the unit still shows active.
	f := containersHost(false, "inactive")
	g := containersHost(true, "on")
	g.out["nft list tables"] = "table inet other\n"
	for name, h := range map[string]*fake{"unit not active": f, "table not listed": g} {
		r := Read(t.Context(), h.env(), web())
		if r.ContainerFirewall != ContainersInactive || !slices.ContainsFunc(r.Items, func(n Note) bool { return n.Code == NoteContainersInactive }) {
			t.Errorf("%s: %q %v", name, r.ContainerFirewall, r.Items)
		}
		if p := find(t, r, "tcp", "0.0.0.0", 8080); p.Reach != ReachOpen || !strings.Contains(p.ReachNote, "past firewalld") {
			t.Errorf("%s: %+v", name, p)
		}
	}
}
