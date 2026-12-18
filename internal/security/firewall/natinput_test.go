package firewall

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// dockerNatNft is a host with Docker and no firewall whose whole nat table was loaded with iptables-restore, which
// makes an empty chain INPUT in it.
const dockerNatNft = `table ip filter {
	chain DOCKER {
		ip daddr 172.17.0.2 iifname != "docker0" oifname "docker0" tcp dport 8080 counter packets 0 bytes 0 accept
	}
	chain DOCKER-USER {
	}
	chain FORWARD {
		type filter hook forward priority filter; policy drop;
		counter packets 0 bytes 0 jump DOCKER-USER
	}
	chain INPUT {
		type filter hook input priority filter; policy accept;
	}
}
table ip nat {
	chain DOCKER {
		iifname != "docker0" tcp dport 8080 counter packets 0 bytes 0 dnat to 172.17.0.2:8080
	}
	chain PREROUTING {
		type nat hook prerouting priority dstnat; policy accept;
		fib daddr type local counter packets 0 bytes 0 jump DOCKER
	}
	chain INPUT {
		type nat hook input priority 100; policy accept;
	}
}
table ip6 filter {
	chain INPUT {
		type filter hook input priority filter; policy accept;
	}
}
table ip6 nat {
	chain INPUT {
		type nat hook input priority 100; policy accept;
	}
}
`

func TestNatChainAtTheInputIsNoFirewall(t *testing.T) {
	f := &fake{files: baseFiles(), root: true, out: map[string]string{"nft list ruleset": dockerNatNft}}
	if r := Read(context.Background(), f.env(), nil); r.Kind != KindNone || r.Active {
		t.Fatalf("report %+v", r)
	}
}

func TestFilterRuleNextToANatChainStillCounts(t *testing.T) {
	text := strings.Replace(dockerNatNft, "type filter hook input priority filter; policy accept;",
		"type filter hook input priority filter; policy accept;\n\t\ttcp dport 22 drop", 1)
	f := &fake{files: baseFiles(), root: true, out: map[string]string{"nft list ruleset": text}}
	if r := Read(context.Background(), f.env(), nil); r.Kind != KindNftables {
		t.Fatalf("report %+v", r)
	}
	rs := parseNft(text)
	if len(rs.v4.rules) != 1 || rs.v4.rules[0].unclear || rs.v4.rules[0].accept || len(rs.v6.rules) != 0 {
		t.Fatalf("v4 %+v, v6 %+v", rs.v4.rules, rs.v6.rules)
	}
}

// A nat chain is not taken over as rules for incoming connections. One of nftables itself would go with nftables, so
// it stands in the way; one made with iptables does not.
func TestTakeoverDoesNotReadANatChainAsInputRules(t *testing.T) {
	native := nftHost + `table ip own {
	chain translate {
		type nat hook input priority 100; policy accept;
		ip saddr 10.0.0.0/8 counter snat to 10.0.0.1
	}
}
`
	tk := mapTakeover(KindNftables, hostfirewall.TakeoverSources{Nft: native})
	if len(tk.Problems) != 1 || !strings.Contains(tk.Problems[0], "nftables ip own translate does more than") {
		t.Fatalf("problems %q", tk.Problems)
	}
	made := strings.Replace(dockerNatNft, "type nat hook input priority 100; policy accept;",
		"type nat hook input priority 100; policy accept;\n\t\tip saddr 10.0.0.0/8 counter snat to 10.0.0.1", 1)
	if madeWithIptables(made) {
		t.Error("a nat rule counts as an input rule of iptables")
	}
}
