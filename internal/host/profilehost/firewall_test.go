package profilehost

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// fwHost is an invented host with a firewall. The comparison only reads, so any other program than the ones it plays fails.
type fwHost struct {
	sshHost
	kind  string // "ufw", "firewalld", "nftables", "plesk" or "none"
	files map[string]string
	// ports, services and rich are the default zone public of firewalld; zones are further zones as firewall-cmd lists them.
	ports, services, rich, zones string
	docker                       string // the chain DOCKER of nat
	oldSSH                       int
	calls                        map[string]int
}

func (w *fwHost) run(ctx context.Context, name string, args ...string) ([]byte, error) {
	call := name + " " + strings.Join(args, " ")
	w.calls[call]++
	if call == "systemctl is-active "+w.kind {
		return []byte("active\n"), nil
	}
	if name == "systemctl" || name == "sshd" {
		return w.sshHost.run(ctx, name, args...)
	}
	answers := map[string]string{}
	if w.docker != "" {
		answers["iptables -t nat -S DOCKER"], answers["iptables -S DOCKER-USER"] = w.docker, "-N DOCKER-USER\n"
	}
	if w.kind == "firewalld" {
		maps.Copy(answers, map[string]string{
			"firewall-cmd --get-default-zone": "public\n",
			"firewall-cmd --list-all-zones": "public (default, active)\n  target: default\n  interfaces: eth0\n  sources: \n  services: " + w.services +
				"\n  ports: " + w.ports + "\n  rich rules: \n" + w.rich + "\n" + w.zones,
			"firewall-cmd --zone=public --list-ports":    w.ports + "\n",
			"firewall-cmd --zone=public --list-services": w.services + "\n",
			"firewall-cmd --info-service=ssh":            "ssh\n  ports: 22/tcp\n  destination: \n",
			"firewall-cmd --info-service=cockpit":        "cockpit\n  ports: 9090/tcp\n  destination: \n",
			"firewall-cmd --info-service=dhcpv6-client":  "dhcpv6-client\n  ports: 546/udp\n  destination: ipv6:fe80::/64\n",
		})
	}
	if out, ok := answers[strings.Replace(call, "--permanent ", "", 1)]; ok {
		return []byte(out), nil
	}
	return nil, errors.New("exit status 1")
}

func rule(action, proto, port, from, comment string) string {
	line := fmt.Sprintf("### tuple ### %s %s %s 0.0.0.0/0 any %s in", action, proto, port, from)
	if comment != "" {
		line += " comment=" + hex.EncodeToString([]byte(comment))
	}
	return line + "\n"
}

func allow(proto, port, comment string) string {
	return rule("allow", proto, port, "0.0.0.0/0", comment)
}

// look is the report of the firewall: demo-web listens on 8080, and sshd on oldSSH where that is set.
func (w *fwHost) look(context.Context, hostfirewall.Env) FirewallSeen {
	after, _ := os.ReadFile(w.root + hostfirewall.AfterRules[0])
	seen := FirewallSeen{Leads: w.kind, ContainersOn: hostfirewall.HasContainerBlock(after), Listening: []Listener{{8080, "tcp", "demo-web"}}}
	if w.oldSSH != 0 {
		seen.Listening = append(seen.Listening, Listener{w.oldSSH, "tcp", "sshd"})
	}
	return seen
}

// setup writes the files of the host and returns how the blocks read its firewall and SSH server.
func (w *fwHost) setup(t *testing.T) (Firewall, SSH) {
	t.Helper()
	w.sshHost.compare(t, "")
	w.calls = map[string]int{}
	files := map[string]string{"etc/ufw/ufw.conf": "ENABLED=no\n", "etc/default/ufw": "IPV6=yes\nDEFAULT_INPUT_POLICY=\"DROP\"\n",
		"etc/ufw/user.rules": allow("tcp", "22", "demo ssh"), "etc/qhost-deploy/keep": "", "etc/qhost/keep": "",
		"etc/ufw/after.rules": "*filter\nCOMMIT\n", "etc/ufw/after6.rules": "*filter\nCOMMIT\n", "etc/os-release": "ID=debian\n",
		"proc/net/tcp": "head\n"}
	if w.kind == "ufw" {
		files["etc/ufw/ufw.conf"] = "ENABLED=yes\n"
	}
	if w.docker != "" {
		files["etc/docker/daemon.json"] = "{}"
	}
	for name, content := range w.files {
		files[name] = content
	}
	if _, ok := files["etc/ufw/user6.rules"]; !ok {
		files["etc/ufw/user6.rules"] = strings.ReplaceAll(files["etc/ufw/user.rules"], "0.0.0.0/0", "::/0")
	}
	for name, content := range files {
		w.write(t, name, content)
	}
	fw := Firewall{Look: w.look, Host: func() hostchange.FirewallHost {
		return hostchange.FirewallHost{Root: w.root, Env: hostfirewall.Env{FS: os.DirFS(w.root), Run: w.run, IsRoot: func() bool { return true }},
			SSHPorts: func(context.Context) ([]int, error) {
				var out []int
				for _, p := range w.sshHost.ports {
					var n int
					_, _ = fmt.Sscan(p, &n)
					out = append(out, n)
				}
				return out, nil
			}}
	}}
	sshd := SSH{Actor: func() int { return 1000 }, Host: func() hostchange.SSHHost {
		return hostchange.SSHHost{Root: w.root, Env: pkgmgr.Env{Run: w.run, FS: os.DirFS(w.root)}, Changes: func() ([]hostchange.Entry, error) { return w.sshHost.entries, nil }}
	}}
	return fw, sshd
}

// compare returns the comparison of a profile, given by its entries, with the host; the entry firewall is last.
func (w *fwHost) compare(t *testing.T, entries string) profile.Drift {
	t.Helper()
	fw, sshd := w.setup(t)
	eff, err := profile.Merge(map[profile.Layer][]byte{profile.LayerBase: []byte("format: 1\n" + entries + "\n")})
	if err != nil {
		t.Fatal(err)
	}
	drifts := profile.CompareWanted(t.Context(), eff, profile.Env{Root: true, Firewall: func(ctx context.Context, want profile.SSHWant) (profile.FirewallPlanner, error) {
		return readFirewall(ctx, fw, sshd, want)
	}})
	for i := range drifts {
		if drifts[i].Block == "firewall" {
			return drifts[i]
		}
	}
	t.Fatal("no comparison of the firewall")
	return profile.Drift{}
}

const (
	fwNone = "firewall: {ports: []}"
	fwWeb  = "firewall: {ports: [{port: 443, reason: demo web}]}"
	fwSSH  = "firewall: {ports: [{port: 22, reason: demo login}]}"
)

// hub is the state of a hub of the VPN of qhost on the port 51820.
const hub = `{"format": 1, "hub": {"interface": "qhost0", "dns_name": "vpn.example.test", "network": "10.99.0.0/24", "address": "10.99.0.1", "port": 51820}}`

func ufw(rules string) map[string]string {
	return map[string]string{"etc/ufw/user.rules": allow("tcp", "22", "demo ssh") + rules}
}

func with(files map[string]string, name, content string) map[string]string {
	files[name] = content
	return files
}

type fwCase struct {
	host    fwHost
	entries string
	status  profile.Status
	steps   []string
	want    []string
}

func checkFirewall(t *testing.T, cases map[string]fwCase) {
	t.Helper()
	for name, tt := range cases {
		d := tt.host.compare(t, tt.entries)
		if d.Status != tt.status || !slices.Equal(stepTexts(d.Steps), tt.steps) {
			t.Errorf("%s: %s %q %q", name, d.Status, stepTexts(d.Steps), d.Message)
		}
		for _, w := range tt.want {
			if !strings.Contains(d.Message, w) {
				t.Errorf("%s: %q is missing in %q", name, w, d.Message)
			}
		}
		for call, n := range tt.host.calls {
			if n > 1 && strings.HasPrefix(call, "firewall-cmd") {
				t.Errorf("%s: %q ran %d times", name, call, n)
			}
		}
	}
}

func TestTheFirewallIsComparedWithUfw(t *testing.T) {
	moved := sshHost{ports: []string{"40222"}}
	checkFirewall(t, map[string]fwCase{
		"matches, SSH is noted": {fwHost{kind: "ufw"}, fwNone, profile.StatusFits, nil, []string{"fits; " + profile.FirewallKept + "22/tcp (SSH)"}},
		"matches with SSH":      {fwHost{kind: "ufw"}, fwSSH, profile.StatusFits, nil, []string{"fits"}},
		"off":                   {fwHost{kind: "none"}, fwWeb, profile.StatusDiffers, []string{"firewall.enable"}, []string{profile.FirewallOff}},
		"foreign":               {fwHost{kind: "nftables"}, fwWeb, profile.StatusDiffers, nil, []string{profile.FirewallForeign + "nftables"}},
		"panel":                 {fwHost{kind: "plesk"}, fwNone, profile.StatusDiffers, nil, []string{profile.FirewallForeign + "plesk"}},
		"missing":               {fwHost{kind: "ufw"}, fwWeb, profile.StatusDiffers, []string{"firewall.open 443 tcp demo web"}, []string{profile.FirewallMissing + "443/tcp"}},
		"missing for udp": {fwHost{kind: "ufw", files: ufw(allow("tcp", "443", "x"))}, "firewall: {ports: [{port: 443, reason: a}, {port: 443, proto: udp, reason: b}]}",
			profile.StatusDiffers, []string{"firewall.open 443 udp b"}, []string{"443/udp"}},
		"no reason": {fwHost{kind: "ufw", files: ufw(allow("tcp", "443", ""))}, fwWeb, profile.StatusDiffers, []string{"firewall.reason-set 443 tcp demo web"},
			[]string{profile.FirewallNoReason + "443/tcp"}},
		"IPv4 only": {fwHost{kind: "ufw", files: with(ufw(allow("tcp", "443", "x")), "etc/ufw/user6.rules", "")}, fwWeb, profile.StatusDiffers, nil,
			[]string{"443/tcp (open only: IPv4)", profile.FirewallByHand + "443/tcp: port 443 (tcp) is already open"}},
		"without IPv6": {fwHost{kind: "ufw", files: with(with(ufw(allow("tcp", "443", "x")), "etc/ufw/user6.rules", ""), "etc/default/ufw", "IPV6=no\n")}, fwWeb,
			profile.StatusFits, nil, nil},
		"reason that no action takes": {fwHost{kind: "ufw"}, `firewall: {ports: [{port: 443, reason: "the shop's web"}]}`, profile.StatusDiffers, nil, []string{"the character '"}},
		"extra": {fwHost{kind: "ufw", files: ufw(allow("tcp", "8080", "demo; \x1b[31mshop") + allow("udp", "8080", ""))}, fwNone, profile.StatusDiffers,
			[]string{"firewall.close 8080 tcp", "firewall.close 8080 udp"},
			[]string{profile.FirewallExtra + `8080/tcp (reason "demo, \x1b[31mshop", listening: "demo-web")`, profile.FirewallExtra + "8080/udp"}},
		"some senders only": {fwHost{kind: "ufw", files: ufw(rule("allow", "tcp", "5432", "192.0.2.0/24", "demo db"))}, fwNone, profile.StatusFits, nil,
			[]string{profile.FirewallScoped + "5432/tcp"}},
		"some senders only, wanted": {fwHost{kind: "ufw", files: ufw(rule("allow", "tcp", "443", "192.0.2.0/24", ""))}, fwWeb, profile.StatusDiffers,
			[]string{"firewall.open 443 tcp demo web"}, []string{profile.FirewallMissing + "443/tcp"}},
		"rules for more than a port": {fwHost{kind: "ufw", files: ufw(allow("tcp", "6000:6010", "") + allow("any", "7000", "") + rule("limit", "tcp", "8000", "0.0.0.0/0", ""))}, fwNone,
			profile.StatusDiffers, nil, []string{profile.FirewallExtraByHand + "6000:6010/tcp, 7000/tcp rule for more than one port, 7000/udp rule for more than one port, 8000/tcp limit rule"}},
		"range that is wanted": {fwHost{kind: "ufw", files: ufw(allow("tcp", "6000:6001", "x"))}, "firewall: {ports: [{port: 6000, reason: a}, {port: 6001, reason: a}]}",
			profile.StatusFits, nil, nil},
		"port behind a block": {fwHost{kind: "ufw", files: ufw(rule("deny", "tcp", "8080", "0.0.0.0/0", "") + allow("tcp", "8080", ""))}, fwNone, profile.StatusFits, nil, nil},
		"everything is let in": {fwHost{kind: "ufw", files: with(ufw(""), "etc/default/ufw", "DEFAULT_INPUT_POLICY=\"ACCEPT\"\n")}, fwNone, profile.StatusDiffers, nil,
			[]string{"1:65535/tcp default policy"}},
		"no rules to read": {fwHost{kind: "ufw", files: ufw("### tuple ### allow tcp demo 0.0.0.0/0 any 0.0.0.0/0 in\n")}, fwNone, profile.StatusUnread, nil, []string{"cannot be read"}},
		"SSH only for some": {fwHost{kind: "ufw", files: map[string]string{"etc/ufw/user.rules": rule("allow", "tcp", "22", "10.99.0.0/24", "")}}, fwSSH, profile.StatusDiffers, nil,
			[]string{profile.FirewallSSHShut + "22/tcp"}},
		"SSH left its old port": {fwHost{sshHost: moved, kind: "ufw", files: ufw(allow("tcp", "40222", "SSH server"))}, fwNone, profile.StatusDiffers,
			[]string{"firewall.close 22 tcp"}, []string{profile.FirewallKept + "40222/tcp (SSH)"}},
	})
}

func TestNoStepClosesThePortOfSSHOrOfTheVPN(t *testing.T) {
	trial := []hostchange.Entry{{ID: "demo", Action: hostchange.ActionSSHPort, Args: []string{"40222"}, Result: hostchange.ResultPending, RevertAt: time.Now().Add(time.Hour)}}
	both := ufw(allow("tcp", "40222", "SSH server"))
	checkFirewall(t, map[string]fwCase{
		"port SSH will move to": {fwHost{kind: "ufw", files: both}, "ssh: {port: 40222}\n" + fwNone, profile.StatusFits, nil, []string{"22/tcp (SSH), 40222/tcp (SSH)"}},
		"opened by the block ssh": {fwHost{kind: "ufw"}, "ssh: {port: 40222}\nfirewall: {ports: [{port: 40222, reason: a}]}", profile.StatusFits, nil,
			[]string{profile.FirewallSSHOpens + "40222/tcp"}},
		"both ports in the trial": {fwHost{sshHost: sshHost{ports: []string{"22", "40222"}}, kind: "ufw", files: both}, fwNone, profile.StatusFits, nil,
			[]string{"22/tcp (SSH), 40222/tcp (SSH)"}},
		"port of a move that began":       {fwHost{sshHost: sshHost{entries: trial}, kind: "ufw", files: both}, fwNone, profile.StatusFits, nil, []string{"40222/tcp (SSH)"}},
		"sshd that did not read its file": {fwHost{sshHost: sshHost{ports: []string{"40222"}}, kind: "ufw", files: both, oldSSH: 22}, fwNone, profile.StatusFits, nil, []string{"22/tcp (SSH)"}},
		"SSH cannot be read":              {fwHost{sshHost: sshHost{broken: true}, kind: "ufw", files: ufw(allow("tcp", "8080", ""))}, fwNone, profile.StatusUnread, nil, []string{"the port of SSH is not known"}},
		"hub": {fwHost{kind: "ufw", files: with(ufw(allow("udp", "51820", "WireGuard")+allow("tcp", "51820", "")), "etc/qhost/vpn.json", hub)}, fwNone, profile.StatusDiffers,
			[]string{"firewall.close 51820 tcp"}, []string{"22/tcp (SSH), 51820/udp (VPN)"}},
		"hub with firewalld": {fwHost{kind: "firewalld", services: "ssh", ports: "51820/udp", files: map[string]string{"etc/qhost/vpn.json": hub}}, fwNone, profile.StatusFits, nil,
			[]string{"22/tcp (SSH), 51820/udp (VPN)"}},
		"VPN cannot be read": {fwHost{kind: "ufw", files: with(ufw(allow("udp", "51820", "")), "etc/qhost/vpn.json", `{"format": 99}`)}, fwNone, profile.StatusUnread, nil,
			[]string{"the port of the VPN is not known"}},
		"VPN without its state": {fwHost{kind: "ufw", files: with(ufw(allow("udp", "51820", "")), "etc/wireguard/qhost0.conf", "demo")}, fwNone, profile.StatusUnread, nil,
			[]string{"names no VPN"}},
	})
}

func TestTheFirewallIsComparedWithFirewalld(t *testing.T) {
	reasons := func(port int) map[string]string {
		return map[string]string{hostfirewall.ReasonsFile[1:]: string(hostfirewall.ReasonsFileContent([]hostfirewall.PortReason{{Port: port, Protocol: "tcp", Reason: "demo reason"}}))}
	}
	checkFirewall(t, map[string]fwCase{
		"services and zones": {fwHost{kind: "firewalld", services: "ssh cockpit dhcpv6-client", zones: "docker (active)\n  interfaces: docker0\ninternal (active)\n  interfaces: eth1\n"},
			fwNone, profile.StatusDiffers, nil, []string{profile.FirewallExtraByHand + "9090/tcp service cockpit", profile.FirewallScoped + "546/udp service dhcpv6-client",
				profile.FirewallZones + "internal", "22/tcp (SSH)"}},
		"service that is wanted": {fwHost{kind: "firewalld", services: "ssh", files: reasons(22)}, fwSSH, profile.StatusFits, nil, nil},
		"no reason":              {fwHost{kind: "firewalld", services: "ssh"}, fwSSH, profile.StatusDiffers, []string{"firewall.reason-set 22 tcp demo login"}, nil},
		"missing and extra": {fwHost{kind: "firewalld", services: "ssh", ports: "8080/tcp 6000-6010/udp", files: reasons(8080)}, fwWeb, profile.StatusDiffers,
			[]string{"firewall.open 443 tcp demo web", "firewall.close 8080 tcp"}, []string{`8080/tcp (reason "demo reason"`, "to close by hand: 6000:6010/udp"}},
		"SSH left the service": {fwHost{sshHost: sshHost{ports: []string{"40222"}}, kind: "firewalld", services: "ssh", ports: "40222/tcp"}, fwNone, profile.StatusDiffers,
			[]string{"firewall.close 22 tcp"}, []string{"40222/tcp (SSH)"}},
		"rich rules": {fwHost{kind: "firewalld", rich: "\trule family=\"ipv4\" source address=\"10.99.0.0/24\" port port=\"22\" protocol=\"tcp\" accept\n\trule port port=\"9000\" protocol=\"tcp\" accept\n"},
			fwNone, profile.StatusDiffers, nil, []string{"to close by hand: 9000/tcp rich rule", profile.FirewallScoped + "22/tcp rich rule"}},
	})
}

func TestThePortsOfContainers(t *testing.T) {
	nat := "-A DOCKER ! -i docker0 -p tcp -m tcp --dport 8080 -j DNAT --to-destination 172.17.0.2:80\n"
	block := func(files map[string]string) map[string]string {
		for _, f := range hostfirewall.AfterRules {
			files[f[1:]] = hostfirewall.ContainerBlock(nil)
		}
		return files
	}
	checkFirewall(t, map[string]fwCase{
		"past the firewall": {fwHost{kind: "ufw", docker: nat}, fwWeb, profile.StatusDiffers, []string{"firewall.open 443 tcp demo web", "firewall.containers"},
			[]string{profile.FirewallContainers + ": 8080/tcp"}},
		"closed": {fwHost{kind: "ufw", docker: nat, files: block(ufw(""))}, fwNone, profile.StatusFits, nil, []string{profile.FirewallPublished + "8080/tcp"}},
		"backend that qhost does not change": {fwHost{kind: "ufw", docker: nat, files: map[string]string{"etc/docker/daemon.json": `{"firewall-backend": "nftables"}`}}, fwNone,
			profile.StatusDiffers, nil, []string{profile.FirewallContainers, profile.FirewallByHand + "Docker writes its rules with nftables"}},
	})
	w := fwHost{kind: "ufw", docker: nat, files: block(ufw(allow("tcp", "8080", "published by Docker")))}
	d := w.compare(t, fwNone)
	if len(d.Steps) != 1 || d.Steps[0].Port == nil || !d.Steps[0].Port.Docker || d.Steps[0].Port.Reason != "published by Docker" || !slices.Equal(d.Steps[0].Port.Listening, []string{"demo-web"}) {
		t.Fatalf("the step does not name the container: %+v, %q", d.Steps, d.Message)
	}
}
