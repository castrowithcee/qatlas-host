package firewall

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const procHead = "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"

// sock is one line of /proc/net/tcp or udp.
func sock(addr string, st string, uid, inode string) string {
	return "   0: " + addr + " 00000000:0000 " + st + " 00000000:00000000 00:00000000 00000000     " + uid + "        0 " + inode + " 1 0000000000000000 100 0 0 10 0\n"
}

// A host with sshd on 22 and a web server on 80 and 8080 for everyone, a database on 5432 and a print service on
// loopback 631.
func baseFiles() fstest.MapFS {
	return fstest.MapFS{
		"proc/net/tcp": {Data: []byte(procHead +
			sock("00000000:0016", "0A", "0", "1001") + sock("00000000:0050", "0A", "33", "1002") +
			sock("0A0200C0:1F90", "0A", "33", "1003") + sock("00000000:1538", "0A", "70", "1004") +
			sock("0100007F:0277", "0A", "0", "1005") + sock("00000000:0050", "01", "33", "1006"))},
		"proc/net/tcp6": {Data: []byte(procHead + sock("00000000000000000000000000000000:0016", "0A", "0", "1007"))},
		"proc/net/udp":  {Data: []byte(procHead + sock("00000000:0044", "07", "0", "1008"))},
		"etc/passwd":    {Data: []byte("root:x:0:0::/root:/bin/sh\nwww-data:x:33:33::/var/www:/bin/sh\npostgres:x:70:70::/var/lib:/bin/sh\n")},
		"proc/100/comm": {Data: []byte("sshd\n")},
		"proc/100/fd/3": {Data: []byte("socket:[1001]"), Mode: fs.ModeSymlink},
		"proc/100/fd/4": {Data: []byte("/dev/null"), Mode: fs.ModeSymlink},
	}
}

// fake is the environment: answers by command line; a command without answer fails.
type fake struct {
	files fstest.MapFS
	out   map[string]string
	root  bool
	ran   []string
}

func (f *fake) env() Env {
	return Env{FS: f.files, IsRoot: func() bool { return f.root }, Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
		line := strings.Join(append([]string{name}, args...), " ")
		f.ran = append(f.ran, line)
		if out, ok := f.out[line]; ok {
			return []byte(out), nil
		}
		return nil, errors.New("no such command in the test")
	}}
}

func find(t *testing.T, r Report, proto, addr string, port int) Port {
	t.Helper()
	for _, p := range r.Ports {
		if p.Protocol == proto && p.Address == addr && p.Port == port {
			return p
		}
	}
	t.Fatalf("no port %s %s:%d in %+v", proto, addr, port, r.Ports)
	return Port{}
}

func ufwHost(root bool) *fake {
	f := &fake{files: baseFiles(), root: root, out: map[string]string{
		"systemctl is-active ufw": "active\n",
		"ufw status verbose": `Status: active
Logging: on (low)
Default: deny (incoming), allow (outgoing), disabled (routed)
New profiles: skip

To                         Action      From
--                         ------      ----
22/tcp                     ALLOW IN    Anywhere
80/tcp                     ALLOW IN    Anywhere
5432/tcp                   ALLOW IN    192.0.2.0/24
22/tcp (v6)                ALLOW IN    Anywhere (v6)
53                         ALLOW OUT   Anywhere
`}}
	f.files["etc/ufw/ufw.conf"] = &fstest.MapFile{Data: []byte("# comment\nENABLED=yes\nLOGLEVEL=low\n")}
	return f
}

func TestUFWWithRootJudgesEveryPort(t *testing.T) {
	r := Read(context.Background(), ufwHost(true).env(), nil)
	if r.Kind != KindUFW || r.Control != ControlCanLead || !r.Active || r.Rules != RulesRead {
		t.Fatalf("report %+v", r)
	}
	want := map[int]Reach{22: ReachOpen, 80: ReachOpen, 5432: ReachLimited, 8080: ReachBlocked, 631: ReachLocal}
	for _, p := range r.Ports {
		if w, ok := want[p.Port]; ok && p.Protocol == "tcp" && p.Reach != w {
			t.Errorf("port %d: %s (%s), want %s", p.Port, p.Reach, p.ReachNote, w)
		}
	}
}

func TestUFWApplicationProfileIsUnclear(t *testing.T) {
	f := ufwHost(true)
	f.out["ufw status verbose"] += "OpenSSH                    ALLOW IN    Anywhere\n"
	r := Read(context.Background(), f.env(), nil)
	if p := find(t, r, "tcp", "192.0.2.10", 8080); p.Reach != ReachUnknown {
		t.Errorf("a profile may name this port: %+v", p)
	}
	if p := find(t, r, "tcp", "0.0.0.0", 22); p.Reach != ReachOpen {
		t.Errorf("the rule before the profile decides: %+v", p)
	}
}

func TestUFWCommentIsNoPartOfTheSender(t *testing.T) {
	for _, c := range []struct {
		line           string
		scoped, wantV6 bool
	}{
		{"22/tcp                     ALLOW IN    Anywhere                   # demo", false, false},
		{"22/tcp (v6)                ALLOW IN    Anywhere (v6)              # demo", false, true},
		{"22/tcp                     ALLOW IN    192.0.2.7                  # demo", true, false},
		{"22/tcp                     ALLOW IN    Anywhere                   # demo (v6)", false, false},
	} {
		ru, isV6, ok := parseUFWRule(c.line)
		if !ok || !ru.accept || ru.unclear || ru.scoped != c.scoped || isV6 != c.wantV6 || len(ru.ports) != 1 || ru.ports[0].lo != 22 {
			t.Errorf("%q: %+v, v6 %v, ok %v", c.line, ru, isV6, ok)
		}
	}
}

func TestUFWWithoutRootSaysTheRulesNeedRoot(t *testing.T) {
	f := ufwHost(false)
	r := Read(context.Background(), f.env(), nil)
	if r.Kind != KindUFW || r.Rules != RulesNeedRoot || !slices.Contains(r.Notes, NeedsRootNote) {
		t.Fatalf("report %+v", r)
	}
	for _, c := range f.ran {
		if strings.HasPrefix(c, "ufw ") {
			t.Errorf("ran %q without root", c)
		}
	}
	if p := find(t, r, "tcp", "0.0.0.0", 22); p.Reach != ReachUnknown {
		t.Errorf("sshd: %+v", p)
	}
	if p := find(t, r, "tcp", "127.0.0.1", 631); p.Reach != ReachLocal {
		t.Errorf("loopback: %+v", p)
	}
}

func TestPortsShowProtocolAddressAndOrigin(t *testing.T) {
	r := Read(context.Background(), ufwHost(false).env(), nil)
	ssh := find(t, r, "tcp", "0.0.0.0", 22)
	if ssh.Origin != OriginHost || ssh.Service != "sshd" || ssh.User != "root" {
		t.Errorf("ssh %+v", ssh)
	}
	if web := find(t, r, "tcp", "192.0.2.10", 8080); web.User != "www-data" || web.Service != "" {
		t.Errorf("a program of another account stays unnamed: %+v", web)
	}
	find(t, r, "tcp", "::", 22)
	find(t, r, "udp", "0.0.0.0", 68)
	for _, p := range r.Ports {
		if p.Port == 80 && p.Protocol == "tcp" && p.Address != "0.0.0.0" {
			t.Errorf("a connected socket is no listener: %+v", p)
		}
	}
}

func TestPleskLeadsAndIsForeign(t *testing.T) {
	f := ufwHost(false)
	f.files["usr/local/psa/version"] = &fstest.MapFile{Data: []byte("18.0\n")}
	f.files["opt/psa/var/modules/firewall/firewall-active.sh"] = &fstest.MapFile{}
	r := Read(context.Background(), f.env(), nil)
	if r.Kind != KindPlesk || r.Control != ControlForeign || !r.Active {
		t.Fatalf("report %+v", r)
	}
}

func TestPleskWithoutItsFirewallModuleDoesNotLead(t *testing.T) {
	f := ufwHost(false)
	f.files["usr/local/psa/version"] = &fstest.MapFile{}
	if r := Read(context.Background(), f.env(), nil); r.Kind != KindUFW {
		t.Fatalf("kind %s", r.Kind)
	}
}

const nftRuleset = `table inet filter {
	chain input {
		type filter hook input priority filter; policy drop;
		ct state established,related accept
		iif "lo" accept
		ip saddr 192.0.2.0/24 tcp dport 5432 accept
		tcp dport { 22, 8000-8100 } ct state new accept comment "web"
		udp dport 68 accept
		meta l4proto ipv6-icmp accept
	}
}
table ip docker-bridges {
	chain filter-INPUT {
		type filter hook input priority filter; policy accept;
		jump foo
	}
}
`

func TestNftablesServiceReadsTheInputChain(t *testing.T) {
	f := &fake{files: baseFiles(), root: true, out: map[string]string{
		"systemctl is-active nftables": "active\n", "nft list ruleset": nftRuleset}}
	r := Read(context.Background(), f.env(), nil)
	if r.Kind != KindNftables || r.Control != ControlAssessOnly || r.Rules != RulesRead {
		t.Fatalf("report %+v", r)
	}
	want := map[int]Reach{22: ReachOpen, 8080: ReachOpen, 5432: ReachLimited, 80: ReachBlocked}
	for _, p := range r.Ports {
		if w, ok := want[p.Port]; ok && p.Protocol == "tcp" && p.Reach != w && p.Address != "127.0.0.1" {
			t.Errorf("port %d: %s (%s), want %s", p.Port, p.Reach, p.ReachNote, w)
		}
	}
	if p := find(t, r, "udp", "0.0.0.0", 68); p.Reach != ReachOpen {
		t.Errorf("udp %+v", p)
	}
}

const iptablesInput = `-P INPUT DROP
-A INPUT -i lo -j ACCEPT
-A INPUT -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT
-A INPUT -p tcp -m tcp --dport 22 -j ACCEPT
-A INPUT -p tcp -m multiport --dports 80,443 -j ACCEPT
-A INPUT -s 192.0.2.0/24 -p tcp -m tcp --dport 5432 -j ACCEPT
-A INPUT -p icmp -j ACCEPT
-A INPUT -p tcp -m tcp --dport 8080 -j DROP
`

func TestIptablesLoadedByHandIsFoundOnlyAsRoot(t *testing.T) {
	out := map[string]string{"nft list ruleset": "", "iptables -S INPUT": iptablesInput, "ip6tables -S INPUT": "-P INPUT DROP\n"}
	r := Read(context.Background(), (&fake{files: baseFiles(), root: true, out: out}).env(), nil)
	if r.Kind != KindIptables || r.Control != ControlAssessOnly || r.Rules != RulesRead {
		t.Fatalf("report %+v", r)
	}
	want := map[int]Reach{22: ReachOpen, 5432: ReachLimited, 8080: ReachBlocked, 80: ReachOpen}
	for _, p := range r.Ports {
		if w, ok := want[p.Port]; ok && p.Protocol == "tcp" && p.Address != "127.0.0.1" && p.Address != "::" && p.Reach != w {
			t.Errorf("port %d: %s (%s), want %s", p.Port, p.Reach, p.ReachNote, w)
		}
	}
	// IPv6 has the default drop only.
	if p := find(t, r, "tcp", "::", 22); p.Reach != ReachLimited {
		t.Errorf("dual stack %+v", p)
	}
	noRoot := Read(context.Background(), (&fake{files: baseFiles(), out: out}).env(), nil)
	if noRoot.Kind != KindNone || noRoot.Rules != RulesNeedRoot {
		t.Fatalf("without root %+v", noRoot)
	}
}

func TestIptablesJumpToAnotherChainIsUnclear(t *testing.T) {
	out := map[string]string{"nft list ruleset": "", "iptables -S INPUT": "-P INPUT DROP\n-A INPUT -j custom-input\n",
		"ip6tables -S INPUT": "-P INPUT DROP\n"}
	r := Read(context.Background(), (&fake{files: baseFiles(), root: true, out: out}).env(), nil)
	if p := find(t, r, "tcp", "0.0.0.0", 22); p.Reach != ReachUnknown {
		t.Errorf("%+v", p)
	}
}

func TestNoFirewallWithRootLetsEverythingThrough(t *testing.T) {
	out := map[string]string{"nft list ruleset": "table ip nat {\n}\n", "iptables -S INPUT": "-P INPUT ACCEPT\n"}
	r := Read(context.Background(), (&fake{files: baseFiles(), root: true, out: out}).env(), nil)
	if r.Kind != KindNone || r.Control != ControlCanLead || r.Active {
		t.Fatalf("report %+v", r)
	}
	if p := find(t, r, "tcp", "0.0.0.0", 22); p.Reach != ReachOpen {
		t.Errorf("%+v", p)
	}
}

func TestNoFirewallWithoutRootSaysWhatItCannotSee(t *testing.T) {
	f := &fake{files: baseFiles()}
	f.files["var/lib/dpkg/status"] = &fstest.MapFile{Data: []byte("Package: ufw\nStatus: install ok installed\nVersion: 0.36\n\nPackage: other\nStatus: install ok installed\n")}
	r := Read(context.Background(), f.env(), nil)
	if r.Kind != KindNone || r.Rules != RulesNeedRoot || !slices.Contains(r.Notes, NeedsRootNote) {
		t.Fatalf("report %+v", r)
	}
	if !slices.Contains(r.Notes, "ufw is installed but turned off") {
		t.Errorf("notes %v", r.Notes)
	}
}

func TestUFWInactiveInItsConfigIsNoFirewall(t *testing.T) {
	f := ufwHost(false)
	f.files["etc/ufw/ufw.conf"] = &fstest.MapFile{Data: []byte("ENABLED=no\n")}
	if r := Read(context.Background(), f.env(), nil); r.Kind != KindNone {
		t.Fatalf("kind %s", r.Kind)
	}
}

func web() []Container {
	return []Container{{Engine: control.EngineSystem, Name: "demo-web", Ports: []control.ContainerPort{
		{PrivatePort: 80, PublicPort: 8080, Protocol: "tcp", HostIP: "0.0.0.0"},
		{PrivatePort: 5432, PublicPort: 15432, Protocol: "tcp", HostIP: "127.0.0.1"},
		{PrivatePort: 9000, Protocol: "tcp"},
	}}}
}

func TestContainerPortsReplaceTheProxyAndBypassTheInputRules(t *testing.T) {
	f := ufwHost(true)
	f.files["etc/docker/daemon.json"] = &fstest.MapFile{Data: []byte("{}")}
	f.out["iptables -S DOCKER-USER"] = "-N DOCKER-USER\n-A DOCKER-USER -j RETURN\n"
	r := Read(context.Background(), f.env(), web())
	if r.DockerBackend != DockerIptables {
		t.Fatalf("backend %q", r.DockerBackend)
	}
	var count int
	for _, p := range r.Ports {
		if p.Port == 8080 {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("port 8080 listed %d times: %+v", count, r.Ports)
	}
	c := find(t, r, "tcp", "0.0.0.0", 8080)
	if c.Origin != OriginContainer || c.Engine != control.EngineSystem || c.Container != "demo-web" || c.Reach != ReachOpen {
		t.Errorf("container port %+v", c)
	}
	if l := find(t, r, "tcp", "127.0.0.1", 15432); l.Reach != ReachLocal {
		t.Errorf("loopback publication %+v", l)
	}
}

func TestContainerPortWithRulesInDockerUserOrWithoutRootIsUnknown(t *testing.T) {
	f := ufwHost(true)
	f.out["iptables -S DOCKER-USER"] = "-N DOCKER-USER\n-A DOCKER-USER -s 192.0.2.0/24 -j ACCEPT\n-A DOCKER-USER -j RETURN\n"
	if p := find(t, Read(context.Background(), f.env(), web()), "tcp", "0.0.0.0", 8080); p.Reach != ReachUnknown {
		t.Errorf("rules in DOCKER-USER: %+v", p)
	}
	f = ufwHost(false)
	if p := find(t, Read(context.Background(), f.env(), web()), "tcp", "0.0.0.0", 8080); p.Reach != ReachUnknown {
		t.Errorf("without root: %+v", p)
	}
}

func TestContainerPortWithNftablesBackendIsUnknown(t *testing.T) {
	f := ufwHost(true)
	f.files["etc/docker/daemon.json"] = &fstest.MapFile{Data: []byte(`{"firewall-backend":"nftables"}`)}
	r := Read(context.Background(), f.env(), web())
	if p := find(t, r, "tcp", "0.0.0.0", 8080); r.DockerBackend != DockerNftables || p.Reach != ReachUnknown {
		t.Errorf("%s %+v", r.DockerBackend, p)
	}
}

func TestFailedRulesAreSaidAndNothingIsGuessed(t *testing.T) {
	f := ufwHost(true)
	delete(f.out, "ufw status verbose")
	r := Read(context.Background(), f.env(), nil)
	if r.Rules != RulesFailed {
		t.Fatalf("rules %s", r.Rules)
	}
	if p := find(t, r, "tcp", "0.0.0.0", 22); p.Reach != ReachUnknown {
		t.Errorf("%+v", p)
	}
}

// qhostChain is DOCKER-USER as the block of qhost fills it when ufw allows 8080/tcp.
const qhostChain = "-N DOCKER-USER\n" +
	"-A DOCKER-USER -m conntrack --ctstate RELATED,ESTABLISHED -m comment --comment qhost -j RETURN\n" +
	"-A DOCKER-USER -p tcp -m conntrack --ctstate DNAT --ctorigdstport 8080 -m comment --comment qhost -j RETURN\n" +
	"-A DOCKER-USER -p tcp -m conntrack --ctstate DNAT -m comment --comment qhost -j DROP\n" +
	"-A DOCKER-USER -p udp -m conntrack --ctstate DNAT -m comment --comment qhost -j DROP\n"

func TestContainerPortsFollowUfwWithTheFirewallForContainers(t *testing.T) {
	f := ufwHost(true)
	f.files["etc/docker/daemon.json"] = &fstest.MapFile{Data: []byte("{}")}
	f.files["etc/ufw/after.rules"] = &fstest.MapFile{Data: []byte("*filter\nCOMMIT\n# BEGIN qhost firewall for containers\n# END qhost firewall for containers\n")}
	f.out["iptables -S DOCKER-USER"] = qhostChain
	containers := web()
	containers[0].Ports = append(containers[0].Ports, control.ContainerPort{PrivatePort: 81, PublicPort: 8081, Protocol: "tcp", HostIP: "0.0.0.0"},
		control.ContainerPort{PrivatePort: 80, PublicPort: 8080, Protocol: "tcp", HostIP: "::"})
	r := Read(context.Background(), f.env(), containers)
	if r.ContainerFirewall != ContainersOn {
		t.Errorf("container firewall %q", r.ContainerFirewall)
	}
	if p := find(t, r, "tcp", "0.0.0.0", 8080); p.Reach != ReachOpen {
		t.Errorf("allowed port: %+v", p)
	}
	if p := find(t, r, "tcp", "0.0.0.0", 8081); p.Reach != ReachBlocked {
		t.Errorf("port ufw does not allow: %+v", p)
	}
	// Without a chain for IPv6 the IPv4 chain decides, as before.
	if p := find(t, r, "tcp", "::", 8080); p.Reach != ReachOpen {
		t.Errorf("IPv6: %+v", p)
	}
	f.out["ip6tables -S DOCKER-USER"] = "-N DOCKER-USER\n"
	if p := find(t, Read(context.Background(), f.env(), containers), "tcp", "::", 8080); p.Reach != ReachOpen {
		t.Errorf("empty IPv6 chain filters nothing: %+v", p)
	}
	f.out["ip6tables -S DOCKER-USER"] = strings.ReplaceAll(qhostChain, "8080", "9999")
	if p := find(t, Read(context.Background(), f.env(), containers), "tcp", "::", 8080); p.Reach != ReachBlocked {
		t.Errorf("IPv6 chain decides IPv6: %+v", p)
	}
	f.out["iptables -S DOCKER-USER"] = qhostChain + "-A DOCKER-USER -s 192.0.2.0/24 -j DROP\n"
	if p := find(t, Read(context.Background(), f.env(), containers), "tcp", "0.0.0.0", 8080); p.Reach != ReachUnknown {
		t.Errorf("further rules of another tool: %+v", p)
	}
}

func TestContainerFirewallState(t *testing.T) {
	f := ufwHost(true)
	if r := Read(context.Background(), f.env(), nil); r.ContainerFirewall != "" {
		t.Errorf("without Docker: %q", r.ContainerFirewall)
	}
	f.files["etc/docker/daemon.json"] = &fstest.MapFile{Data: []byte("{}")}
	f.files["etc/ufw/after.rules"] = &fstest.MapFile{Data: []byte("*filter\nCOMMIT\n")}
	if r := Read(context.Background(), f.env(), nil); r.ContainerFirewall != ContainersOff {
		t.Errorf("without block: %q", r.ContainerFirewall)
	}
	delete(f.files, "etc/ufw/after.rules")
	f.root = false
	if r := Read(context.Background(), f.env(), nil); r.ContainerFirewall != ContainersUnknown {
		t.Errorf("without root: %q", r.ContainerFirewall)
	}
}
