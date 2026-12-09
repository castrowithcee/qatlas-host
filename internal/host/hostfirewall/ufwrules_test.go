package hostfirewall

import (
	"encoding/hex"
	"testing"
	"testing/fstest"
)

func comment(s string) string { return " comment=" + hex.EncodeToString([]byte(s)) }

func TestReadUFWRulesWithComments(t *testing.T) {
	v4 := "*filter\n:ufw-user-input - [0:0]\n\n### RULES ###\n\n" +
		"### tuple ### allow tcp 8080 0.0.0.0/0 any 0.0.0.0/0 in" + comment("demo shop") + "\n" +
		"-A ufw-user-input -p tcp --dport 8080 -j ACCEPT\n\n" +
		"### tuple ### allow udp 51820 0.0.0.0/0 any 0.0.0.0/0 in\n" +
		"### tuple ### allow tcp 9000:9010 0.0.0.0/0 any 0.0.0.0/0 in" + comment("demo range") + "\n" +
		"### tuple ### allow tcp 5432 0.0.0.0/0 any 192.0.2.7 in" + comment("demo db") + "\n" +
		"### tuple ### allow any 53 0.0.0.0/0 any 0.0.0.0/0 in" + comment("demo dns") + "\n" +
		"### tuple ### deny tcp 23 0.0.0.0/0 any 0.0.0.0/0 in" + comment("demo no") + "\n" +
		"### tuple ### allow tcp 443 0.0.0.0/0 any 0.0.0.0/0 out" + comment("demo out") + "\n" +
		"### tuple ### allow tcp 7000 0.0.0.0/0 any 0.0.0.0/0 in_eth0" + comment("demo iface") + "\n"
	v6 := "### tuple ### allow tcp 8080 ::/0 any ::/0 in" + comment("demo shop") + "\n"
	rules, err := ReadUFWRules(fstest.MapFS{
		"etc/ufw/user.rules":  {Data: []byte(v4)},
		"etc/ufw/user6.rules": {Data: []byte(v6)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := ReasonFor(rules, "tcp", 8080); got != "demo shop" {
		t.Errorf("8080: %q", got)
	}
	if got := ReasonFor(rules, "tcp", 9005); got != "demo range" {
		t.Errorf("range: %q", got)
	}
	if got := ReasonFor(rules, "udp", 53); got != "demo dns" {
		t.Errorf("both protocols: %q", got)
	}
	for _, none := range []struct {
		proto string
		port  int
	}{{"udp", 51820}, {"tcp", 23}, {"tcp", 443}, {"udp", 8080}} {
		if got := ReasonFor(rules, none.proto, none.port); got != "" {
			t.Errorf("%v: unexpected %q", none, got)
		}
	}
	open := OpenPorts(rules)
	// 8080 once for both families and 51820 without a reason; a rule for one interface, one for some senders, a
	// range and a rule for both protocols are no single open port.
	var found []int
	for _, p := range open {
		found = append(found, p.Port)
	}
	want := []int{8080, 51820}
	if len(found) != len(want) {
		t.Fatalf("open ports %v, want %v", found, want)
	}
	for i := range want {
		if found[i] != want[i] {
			t.Fatalf("open ports %v, want %v", found, want)
		}
	}
}

func TestReadUFWRulesNeedsRoot(t *testing.T) {
	if _, err := ReadUFWRules(fstest.MapFS{}); err == nil {
		t.Fatal("a missing or unreadable rule file must be an error")
	}
}
