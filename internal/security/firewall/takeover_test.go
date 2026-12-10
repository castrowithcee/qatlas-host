package firewall

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// nftHost is a host whose nftables service holds the firewall, with the tables of Docker and fail2ban beside it.
const nftHost = `table inet filter {
	chain input {
		type filter hook input priority filter; policy drop;
		iif "lo" accept
		ct state established,related accept
		ct state invalid drop
		ip protocol icmp accept
		meta l4proto ipv6-icmp accept
		ip6 nexthdr icmpv6 icmpv6 type { nd-neighbor-solicit, nd-router-advert } accept
		tcp dport 22 ct state new counter packets 3 bytes 180 accept comment "ssh of the demo host"
		tcp dport { 80, 443 } accept
		tcp dport 6000-6010 accept
		udp dport 51820 accept
		tcp dport 23 reject with tcp reset
		counter packets 0 bytes 0 reject with icmpx type port-unreachable
	}
	chain forward {
		type filter hook forward priority filter; policy accept;
	}
	chain output {
		type filter hook output priority filter; policy accept;
	}
}
table ip docker-bridges {
	chain filter-forward {
		type filter hook forward priority filter; policy accept;
		oifname "docker0" accept
	}
}
table inet f2b-table {
	set addr-set-sshd {
		type ipv4_addr
		elements = { 192.0.2.66,
			     192.0.2.67 }
	}
	chain f2b-chain {
		type filter hook input priority filter - 1; policy accept;
		tcp dport 22 ip saddr @addr-set-sshd reject with icmp port-unreachable
	}
}
`

func allowsOf(t hostfirewall.Takeover) string { return hostfirewall.FormatAllows(t.Allows) }

func TestTakeoverOfNftablesMapsEveryRuleThatLetsIn(t *testing.T) {
	tk := mapTakeover(KindNftables, hostfirewall.TakeoverSources{Nft: nftHost})
	if !tk.Ready() {
		t.Fatalf("not ready: %q", tk.Blockers())
	}
	if got, want := allowsOf(tk), "22/tcp, 80/tcp, 443/tcp, 6000:6010/tcp, 51820/udp"; got != want {
		t.Errorf("allows %q, want %q", got, want)
	}
	if len(tk.Remove) != 1 || !tk.Remove[0].Same(hostfirewall.Removal{Program: "nft", Family: "inet", Table: "filter", Chain: "input"}) {
		t.Fatalf("remove %+v", tk.Remove)
	}
	for _, want := range []string{"add chain inet filter input { type filter hook input priority filter; policy drop; }\n",
		"flush chain inet filter input\n", "\t\ttcp dport { 80, 443 } accept\n"} {
		if !strings.Contains(tk.Remove[0].Restore, want) {
			t.Errorf("restore lacks %q:\n%s", want, tk.Remove[0].Restore)
		}
	}
	byText := map[string]hostfirewall.TakeoverRule{}
	for _, r := range tk.Rules {
		byText[r.Existing] = r
		if r.Family != "both" || r.Place != "nftables inet filter input" {
			t.Errorf("rule %+v", r)
		}
	}
	if r := byText["tcp dport { 80, 443 } accept"]; !slices.Equal(r.UFW, []string{"allow 80/tcp", "allow 443/tcp"}) {
		t.Errorf("web rule %+v", r)
	}
	for text, note := range map[string]string{`iif "lo" accept`: "itself", "ct state established,related accept": "already open",
		"tcp dport 23 reject with tcp reset": "blocks this by default", "type filter hook input priority filter; policy drop;": "by default too",
		"ip6 nexthdr icmpv6 icmpv6 type { nd-neighbor-solicit, nd-router-advert } accept": "ICMP"} {
		if r := byText[text]; !strings.Contains(r.Note, note) || len(r.UFW) > 0 {
			t.Errorf("%q: %+v, want a note with %q", text, r, note)
		}
	}
}

func TestTakeoverRefusesUnclearNftablesRules(t *testing.T) {
	ruleset := `table inet filter {
	chain input {
		type filter hook input priority filter; policy accept;
		tcp dport 22 accept
		jump demo-rules
		ip saddr 192.0.2.0/24 tcp dport 5432 accept
		tcp dport 8080 limit rate 10/second accept
		udp dport 0-1023 drop
		udp dport 53 accept
		meta l4proto tcp accept
	}
}
`
	tk := mapTakeover(KindNftables, hostfirewall.TakeoverSources{Nft: ruleset})
	if tk.Ready() {
		t.Fatal("ready despite unclear rules")
	}
	want := map[string]string{"jump demo-rules": reasonUnread, "ip saddr 192.0.2.0/24 tcp dport 5432 accept": reasonScoped,
		"tcp dport 8080 limit rate 10/second accept": reasonLimit, "udp dport 53 accept": reasonShadow, "meta l4proto tcp accept": reasonAllPorts,
		"type filter hook input priority filter; policy accept;": reasonOpen}
	for _, r := range tk.Rules {
		if r.Unclear != want[r.Existing] {
			t.Errorf("%q: unclear %q, want %q", r.Existing, r.Unclear, want[r.Existing])
		}
	}
	if b := tk.Blockers(); len(b) != len(want) || !strings.Contains(b[0], `nftables inet filter input "jump demo-rules"`) {
		t.Errorf("blockers %q", b)
	}
}

func TestTakeoverOfNftablesRefusesWhatItWouldDrop(t *testing.T) {
	ruleset := `table ip filter4 {
	chain input {
		type filter hook input priority 0; policy drop;
		tcp dport 22 accept
	}
	chain forward {
		type filter hook forward priority 0; policy drop;
		iifname "wg0" accept
	}
}
table ip nat {
	chain prerouting {
		type nat hook prerouting priority dstnat; policy accept;
		tcp dport 8443 dnat to 192.0.2.10:443
	}
}
`
	tk := mapTakeover(KindNftables, hostfirewall.TakeoverSources{Nft: ruleset})
	got := strings.Join(tk.Problems, "\n")
	for _, want := range []string{"nftables ip filter4 forward does more", "nftables ip nat prerouting does more", "over IPv6, so every port is open"} {
		if !strings.Contains(got, want) {
			t.Errorf("problems lack %q:\n%s", want, got)
		}
	}
	if allowsOf(tk) != "" {
		t.Errorf("allows %q without IPv6", allowsOf(tk))
	}
}

// iptablesNft is a ruleset that iptables made through its nftables backend, as nft lists it.
const iptablesNft = `table ip filter {
	chain INPUT {
		type filter hook input priority filter; policy drop;
		tcp dport 22 counter packets 0 bytes 0 accept
	}
	chain FORWARD {
		type filter hook forward priority filter; policy drop;
		counter packets 0 bytes 0 jump DOCKER-USER
	}
}
`

func TestTakeoverSendsRulesOfIptablesToIptables(t *testing.T) {
	if !madeWithIptables(iptablesNft) || madeWithIptables(nftHost) {
		t.Fatal("wrong origin of the rules")
	}
	tk := mapTakeover(KindNftables, hostfirewall.TakeoverSources{Nft: iptablesNft})
	if !strings.Contains(strings.Join(tk.Problems, "\n"), "nftables ip filter INPUT holds rules made with iptables") {
		t.Errorf("problems %q", tk.Problems)
	}
	legacy := "*filter\n:INPUT DROP [0:0]\n-A INPUT -p tcp -m tcp --dport 22 -j ACCEPT\nCOMMIT\n"
	tk = mapTakeover(KindNftables, hostfirewall.TakeoverSources{Nft: nftHost, Iptables: legacy})
	if !strings.Contains(strings.Join(tk.Problems, "\n"), "iptables also checks incoming connections") {
		t.Errorf("legacy rules not named: %q", tk.Problems)
	}
}

const saveV4 = `# Generated by iptables-save v1.8.9 on Thu Jan  1 00:00:00 2030
*nat
:PREROUTING ACCEPT [0:0]
:POSTROUTING ACCEPT [0:0]
:DOCKER - [0:0]
-A PREROUTING -m addrtype --dst-type LOCAL -j DOCKER
-A POSTROUTING -s 172.17.0.0/16 ! -o docker0 -j MASQUERADE
-A DOCKER -p tcp -m tcp --dport 8080 -j DNAT --to-destination 172.17.0.2:80
COMMIT
*filter
:INPUT DROP [0:0]
:FORWARD DROP [0:0]
:OUTPUT ACCEPT [0:0]
:f2b-sshd - [0:0]
-A INPUT -p tcp -m multiport --dports 22 -j f2b-sshd
-A INPUT -i lo -j ACCEPT
-A INPUT -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT
-A INPUT -p tcp -m tcp --dport 22 -m comment --comment "ssh \"admin\" access" -j ACCEPT
-A INPUT -p tcp -m multiport --dports 80,443 -j ACCEPT
-A INPUT -p udp -m udp --dport 51820 -j ACCEPT
-A INPUT -p tcp -m tcp --dport 23 -j REJECT --reject-with tcp-reset
-A FORWARD -j DOCKER-USER
-A FORWARD -o docker0 -j DOCKER
-A f2b-sshd -s 192.0.2.66/32 -j REJECT --reject-with icmp-port-unreachable
-A f2b-sshd -j RETURN
COMMIT
`

func TestTakeoverOfIptablesKeepsTheRulesOfOthers(t *testing.T) {
	v6 := strings.ReplaceAll(strings.ReplaceAll(saveV4, "172.17.0.0/16", "fd00:dead::/64"), "192.0.2.66/32", "2001:db8::66/128")
	tk := mapTakeover(KindIptables, hostfirewall.TakeoverSources{Iptables: saveV4, Ip6tables: v6, Nft: nftHost})
	if got := strings.Join(tk.Problems, "\n"); !strings.Contains(got, "nftables inet filter input also checks") {
		t.Errorf("nftables beside iptables not named: %q", got)
	}
	tk = mapTakeover(KindIptables, hostfirewall.TakeoverSources{Iptables: saveV4, Ip6tables: v6})
	if !tk.Ready() {
		t.Fatalf("not ready: %q", tk.Blockers())
	}
	if got, want := allowsOf(tk), "22/tcp, 80/tcp, 443/tcp, 51820/udp"; got != want {
		t.Errorf("allows %q, want %q", got, want)
	}
	if len(tk.Remove) != 12 || tk.Remove[0].Position != 2 || tk.Remove[5].Position != 7 || tk.Remove[6].Program != "ip6tables" {
		t.Fatalf("remove %+v", tk.Remove)
	}
	if got, want := tk.Remove[2].Rule, []string{"-p", "tcp", "-m", "tcp", "--dport", "22", "-m", "comment", "--comment", `ssh "admin" access`, "-j", "ACCEPT"}; !slices.Equal(got, want) {
		t.Errorf("rule %q, want %q", got, want)
	}
	if tk.Rules[0].Note != noteKept || tk.Rules[0].Family != "ipv4" {
		t.Errorf("fail2ban rule %+v", tk.Rules[0])
	}
	pol := func(program, chain string) hostfirewall.Policy {
		return hostfirewall.Policy{Program: program, Chain: chain, Target: "DROP"}
	}
	want := []hostfirewall.Policy{pol("iptables", "INPUT"), pol("iptables", "FORWARD"), pol("ip6tables", "INPUT"), pol("ip6tables", "FORWARD")}
	if !slices.Equal(tk.Policies, want) {
		t.Errorf("policies %+v", tk.Policies)
	}
	if got := tk.SetupArgs(); strings.Join(got, " ") != "iptables 22/tcp 80/tcp 443/tcp 51820/udp" {
		t.Errorf("setup args %q", got)
	}
}

func TestTakeoverRefusesUnclearIptablesRules(t *testing.T) {
	v4 := `*nat
:PREROUTING ACCEPT [0:0]
-A PREROUTING -p tcp -m tcp --dport 80 -j REDIRECT --to-ports 8080
COMMIT
*filter
:INPUT ACCEPT [0:0]
:OUTPUT DROP [0:0]
:demo-rules - [0:0]
-A INPUT -j demo-rules
-A INPUT -s 192.0.2.0/24 -p tcp -m tcp --dport 5432 -j ACCEPT
-A INPUT -p tcp -m tcp --dport 22 -j RETURN
-A INPUT -p tcp -m tcp --dport 22 -j ACCEPT
-A INPUT -p tcp --dport "22 -j ACCEPT
COMMIT
`
	tk := mapTakeover(KindPlesk, hostfirewall.TakeoverSources{Iptables: v4, Failed: []string{"ip6tables-save"}})
	var unclear []string
	for _, r := range tk.Rules {
		if r.Unclear != "" {
			unclear = append(unclear, r.Existing+" | "+r.Unclear)
		}
	}
	want := []string{"-A INPUT -j demo-rules | " + reasonUnread, "-A INPUT -s 192.0.2.0/24 -p tcp -m tcp --dport 5432 -j ACCEPT | " + reasonScoped,
		"-A INPUT -p tcp -m tcp --dport 22 -j RETURN | " + reasonUnread, `-A INPUT -p tcp --dport "22 -j ACCEPT | ` + reasonUnread,
		"-P INPUT ACCEPT | " + reasonOpen}
	if !slices.Equal(unclear, want) {
		t.Errorf("unclear:\n%s\nwant:\n%s", strings.Join(unclear, "\n"), strings.Join(want, "\n"))
	}
	got := strings.Join(tk.Problems, "\n")
	for _, w := range []string{"ip6tables-save failed", "REDIRECT", "-P OUTPUT DROP"} {
		if !strings.Contains(got, w) {
			t.Errorf("problems lack %q:\n%s", w, got)
		}
	}
}

func TestTakeoverNeedsTheSamePortsForIPv4AndIPv6(t *testing.T) {
	v4 := "*filter\n:INPUT DROP [0:0]\n-A INPUT -p tcp -m tcp --dport 22 -j ACCEPT\n-A INPUT -p tcp -m tcp --dport 80 -j ACCEPT\nCOMMIT\n"
	v6 := "*filter\n:INPUT DROP [0:0]\n-A INPUT -p tcp -m tcp --dport 22 -j ACCEPT\nCOMMIT\n"
	tk := mapTakeover(KindIptables, hostfirewall.TakeoverSources{Iptables: v4, Ip6tables: v6})
	if tk.Ready() || !strings.Contains(strings.Join(tk.Problems, ""), "IPv4: 22/tcp, 80/tcp; IPv6: 22/tcp") || len(tk.Allows) != 0 {
		t.Errorf("problems %q, allows %v", tk.Problems, tk.Allows)
	}
	if tk = mapTakeover(KindUFW, hostfirewall.TakeoverSources{}); tk.Ready() {
		t.Error("ufw taken over from ufw")
	}
}

func TestReadTakeoverRunsTheReadersAndFindsTheFirewall(t *testing.T) {
	f := &fake{files: baseFiles(), root: true, out: map[string]string{
		"systemctl is-active nftables": "active\n",
		"nft list ruleset":             nftHost,
		"iptables-save":                "",
	}}
	tk := hostfirewall.ReadTakeover(t.Context(), f.env(), "")
	if tk.Kind != "nftables" || !tk.Ready() || tk.Sources.Nft != nftHost || !slices.Equal(tk.Sources.Failed, []string{"ip6tables-save"}) {
		t.Fatalf("%+v", tk)
	}
	f.out["nft list ruleset"] = iptablesNft
	f.out["iptables-save"] = "*filter\n:INPUT DROP [0:0]\n-A INPUT -p tcp -m tcp --dport 22 -j ACCEPT\nCOMMIT\n"
	if tk = ReadTakeover(t.Context(), f.env(), ""); tk.Kind != "iptables" {
		t.Errorf("rules of iptables-nft taken over as %s", tk.Kind)
	}
}

func TestAllowsFormAndParse(t *testing.T) {
	for _, s := range []string{"22/tcp", "6000:6010/udp"} {
		if a, ok := hostfirewall.ParseAllow(s); !ok || a.String() != s {
			t.Errorf("%s: %+v %v", s, a, ok)
		}
	}
	for _, s := range []string{"022/tcp", "22", "22/icmp", "10:5/tcp", "0/tcp", "22/tcp/x", "6000-6010/tcp"} {
		if _, ok := hostfirewall.ParseAllow(s); ok {
			t.Errorf("%s parsed", s)
		}
	}
}

func TestEveryTakeoverTextHasACode(t *testing.T) {
	seen := map[string]bool{}
	for text, code := range takeCodes {
		if !slices.Contains(hostfirewall.TakeoverCodes, code) || seen[code] {
			t.Errorf("code %q of %q is unknown or used twice", code, text)
		}
		seen[code] = true
	}
	if len(seen) != len(hostfirewall.TakeoverCodes) {
		t.Errorf("%d texts have a code, %d codes exist", len(seen), len(hostfirewall.TakeoverCodes))
	}
	tk := mapTakeover(KindNftables, hostfirewall.TakeoverSources{Nft: nftHost})
	for _, r := range tk.Rules {
		if (r.Note != "" || r.Unclear != "") && r.Code == "" {
			t.Errorf("rule %q has a text without a code", r.Existing)
		}
	}
}
