package firewall

import (
	"testing"
	"testing/fstest"
)

func TestSocketAddressesOfProcNet(t *testing.T) {
	cases := []struct {
		in   string
		addr string
		port int
	}{
		{"0100007F:0277", "127.0.0.1", 631},
		{"0A0200C0:1F90", "192.0.2.10", 8080},
		{"B80D0120000000000000000001000000:01BB", "2001:db8::1", 443},
		{"00000000000000000000000001000000:0016", "::1", 22},
		{"0000000000000000FFFF00000A0200C0:0050", "192.0.2.10", 80},
	}
	for _, c := range cases {
		addr, port, ok := parseSocketAddr(c.in)
		if !ok || addr.String() != c.addr || port != c.port {
			t.Errorf("%s: %v %d %v, want %s %d", c.in, addr, port, ok, c.addr, c.port)
		}
	}
	for _, bad := range []string{"", "zz:0016", "0100007F", "0100007F:zz", "0100:0016"} {
		if _, _, ok := parseSocketAddr(bad); ok {
			t.Errorf("%q was read", bad)
		}
	}
}

func TestUDP6ListenersAndMissingFiles(t *testing.T) {
	files := fstest.MapFS{"proc/net/udp6": {Data: []byte(procHead +
		sock("B80D0120000000000000000001000000:0035", "07", "0", "1") + sock("B80D0120000000000000000001000000:0036", "01", "0", "2"))}}
	ports := hostPorts(files, nil)
	if len(ports) != 1 || ports[0].Address != "2001:db8::1" || ports[0].Protocol != "udp" || ports[0].Port != 53 || ports[0].User != "uid 0" {
		t.Fatalf("ports %+v", ports)
	}
	if got := hostPorts(fstest.MapFS{}, nil); len(got) != 0 {
		t.Fatalf("an unreadable /proc gave %+v", got)
	}
}

func TestIptablesRuleOptions(t *testing.T) {
	rs := parseIptables("-P INPUT ACCEPT\n-A INPUT -p udp -m udp --dport 5000:5010 -j DROP\n-A INPUT ! -s 192.0.2.1/32 -p tcp -j ACCEPT\n-A INPUT -p tcp -m state --state NEW -m comment --comment \"x\" --dport 25 -j ACCEPT\n")
	if r, _ := rs.reach("udp", 5005); r != ReachBlocked {
		t.Errorf("range: %s", r)
	}
	if r, _ := rs.reach("tcp", 25); r != ReachUnknown {
		t.Errorf("a negated rule before: %s", r)
	}
	if r, _ := rs.reach("udp", 53); r != ReachOpen {
		t.Errorf("default: %s", r)
	}
}

func TestNftMoreThanOneInputChainIsNotAssessed(t *testing.T) {
	rs := parseNft("table inet a {\n\tchain input {\n\t\ttype filter hook input priority filter; policy drop;\n\t}\n}\ntable inet b {\n\tchain in {\n\t\ttype filter hook input priority 10; policy accept;\n\t}\n}\n")
	if r, _ := rs.v4.reach("tcp", 22); r != ReachUnknown {
		t.Errorf("%s", r)
	}
}
