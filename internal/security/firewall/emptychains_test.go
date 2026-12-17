package firewall

import (
	"context"
	"slices"
	"testing"
	"testing/fstest"
)

// ufwOffNft is what nft lists after ufw was reset and disabled: the input chain jumps into chains that are empty.
const ufwOffNft = `table ip filter {
	chain INPUT {
		type filter hook input priority filter; policy accept;
		jump ufw-before-logging-input
		jump ufw-before-input
		jump ufw-after-input
	}
	chain ufw-before-logging-input {
	}
	chain ufw-before-input {
		jump ufw-user-input
	}
	chain ufw-after-input {
	}
	chain ufw-user-input {
	}
}
table ip6 filter {
	chain INPUT {
		type filter hook input priority filter; policy accept;
		jump ufw6-before-input
	}
	chain ufw6-before-input {
	}
}
`

func TestUfwTurnedOffLeavesNoFirewallBehind(t *testing.T) {
	out := map[string]string{"nft list ruleset": ufwOffNft}
	f := &fake{files: baseFiles(), root: true, out: out}
	f.files["var/lib/dpkg/status"] = &fstest.MapFile{Data: []byte("Package: ufw\nStatus: install ok installed\nVersion: 0.36\n")}
	r := Read(context.Background(), f.env(), nil)
	if r.Kind != KindNone || r.Active {
		t.Fatalf("report %+v", r)
	}
	if !slices.Contains(r.Notes, "ufw is installed but turned off") {
		t.Errorf("notes %+v", r.Notes)
	}
}

func TestJumpToChainWithRealRuleStillCounts(t *testing.T) {
	text := `table ip other {
	chain in {
		type filter hook input priority filter; policy accept;
		jump a
		goto loop1
	}
	chain a {
		jump b
	}
	chain b {
		tcp dport 22 drop
	}
	chain loop1 {
		jump loop2
	}
	chain loop2 {
		jump loop1
	}
}
`
	rs := parseNft(text)
	if len(rs.v4.rules) != 1 || rs.v4.rules[0].jump != "a" {
		t.Fatalf("rules %+v", rs.v4.rules)
	}
}

func TestIptablesJumpsIntoEmptyChainsDoNotCount(t *testing.T) {
	out := map[string]string{
		"iptables -S INPUT":              "-P INPUT ACCEPT\n-A INPUT -j ufw-before-input\n-A INPUT -j ufw-real\n-A INPUT -j ufw-loop\n",
		"iptables -S ufw-before-input":   "-N ufw-before-input\n",
		"iptables -S ufw-real":           "-N ufw-real\n-A ufw-real -j ufw-inner\n",
		"iptables -S ufw-inner":          "-N ufw-inner\n-A ufw-inner -p tcp -m tcp --dport 22 -j DROP\n",
		"iptables -S ufw-loop":           "-N ufw-loop\n-A ufw-loop -j ufw-loop\n",
		"ip6tables -S INPUT":             "-P INPUT ACCEPT\n-A INPUT -j ufw6-before-input\n",
		"ip6tables -S ufw6-before-input": "-N ufw6-before-input\n",
	}
	f := &fake{files: baseFiles(), root: true, out: out}
	rs, err := iptablesRules(context.Background(), f.env())
	if err != nil {
		t.Fatal(err)
	}
	if len(rs.v4.rules) != 1 || rs.v4.rules[0].jump != "ufw-real" {
		t.Fatalf("v4 %+v", rs.v4.rules)
	}
	if len(rs.v6.rules) != 0 {
		t.Fatalf("v6 %+v", rs.v6.rules)
	}
}
