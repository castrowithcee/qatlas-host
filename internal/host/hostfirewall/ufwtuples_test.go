package hostfirewall

import (
	"reflect"
	"testing"
)

func TestParseUFWTuples(t *testing.T) {
	const world = " 0.0.0.0/0 any 0.0.0.0/0 in"
	p := func(low, high int) []Allow { return []Allow{{Low: low, High: high}} }
	for line, want := range map[string]UFWTuple{
		"allow tcp 443" + world + " comment=64656d6f":       {Action: "allow", Protocol: "tcp", Ports: p(443, 443), Everyone: true, Comment: "demo"},
		"limit_log tcp 22" + world:                          {Action: "limit", Protocol: "tcp", Ports: p(22, 22), Everyone: true},
		"deny any 6000:6010" + world:                        {Action: "deny", Ports: p(6000, 6010), Everyone: true},
		"allow tcp 80,443" + world:                          {Action: "allow", Protocol: "tcp", Ports: []Allow{{Low: 80, High: 80}, {Low: 443, High: 443}}, Everyone: true},
		"allow tcp 22 0.0.0.0/0 any 0.0.0.0/0 OpenSSH - in": {Action: "allow", Protocol: "tcp", Ports: p(22, 22), Everyone: true, Profile: true},
		"allow tcp 443 0.0.0.0/0 any 192.0.2.0/24 in":       {Action: "allow", Protocol: "tcp", Ports: p(443, 443)},
		"allow tcp 443 0.0.0.0/0 any 0.0.0.0/0 in_eth0":     {Action: "allow", Protocol: "tcp", Ports: p(443, 443)},
		"reject tcp x" + world:                              {Action: "reject", Protocol: "tcp", Everyone: true, Unread: true},
		"allow any any" + world:                             {Action: "allow", Everyone: true},
	} {
		got := ParseUFWTuples([]byte("# demo\n### tuple ### " + line + "\n-A ufw-user-input -j ACCEPT\n"))
		if len(got) != 1 || !reflect.DeepEqual(got[0], want) {
			t.Errorf("%s: %+v", line, got)
		}
	}
	for _, line := range []string{"allow tcp 443 0.0.0.0/0 any 0.0.0.0/0 out", "route:allow tcp 443" + world, "allow tcp", "drop tcp 443" + world} {
		if got := ParseUFWTuples([]byte("### tuple ### " + line)); len(got) != 0 {
			t.Errorf("%s: %+v", line, got)
		}
	}
}
