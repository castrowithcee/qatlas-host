package hostfirewall

import (
	"slices"
	"testing"
)

// The lists are printed as firewall-cmd 1.3 and 2.x print them, with invented values.
func TestFirewalldList(t *testing.T) {
	objs := parseFirewalldList("internal\n  target: default\n  interfaces: \n  ports: \n  rich rules: \n\n" +
		"public (default, active)\n  target: default\n  icmp-block-inversion: no\n  interfaces: eth0 demo0\n  sources: \n" +
		"  services: cockpit ssh\n  ports: 8080/tcp 6000-6010/udp\n  forward: yes\n  masquerade: no\n" +
		"  forward-ports: \n\tport=80:proto=tcp:toport=8080:toaddr=\n  rich rules: \n" +
		"\trule family=\"ipv4\" source address=\"198.51.100.7\" reject\n\trule priority=\"-1\" accept\n")
	z, ok := FindFirewalld(objs, "public")
	if len(objs) != 2 || !ok {
		t.Fatalf("objects %+v", objs)
	}
	for list, want := range map[string][]string{
		"interfaces": {"eth0", "demo0"}, "ports": {"8080/tcp", "6000-6010/udp"}, "forward": {"yes"}, "sources": {},
		"forward-ports": {"port=80:proto=tcp:toport=8080:toaddr="},
		"rich rules":    {`rule family="ipv4" source address="198.51.100.7" reject`, `rule priority="-1" accept`},
	} {
		if !slices.Equal(z.Items[list], want) {
			t.Errorf("%s: %q, want %q", list, z.Items[list], want)
		}
	}
	if FirewalldZoneOf(objs, "demo0") != "public" || FirewalldZoneOf(objs, "demo1") != "" {
		t.Error("the zone of an interface is wrong")
	}
	if _, ok := FindFirewalld(objs, "drop"); ok {
		t.Error("found a zone that is not listed")
	}
	for port, want := range map[int]bool{5999: false, 6000: true, 6010: true, 8080: false} {
		if FirewalldInRange(z.Items["ports"], port, "udp") != want {
			t.Errorf("port %d in a range: not %v", port, want)
		}
	}
	if FirewalldInRange(z.Items["ports"], 6005, "tcp") {
		t.Error("a range of the other protocol counts")
	}
}
