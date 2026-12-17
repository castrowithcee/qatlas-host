package profile

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseReadsTypedValuesOfValidEntriesOnly(t *testing.T) {
	key := testKey(t)
	data := "format: 1\nadmin:\n  user: ops\n  keys: [\"" + key + "\"]\n  password: demo-secret-pw-7\n" +
		"ssh: {harden: true, port: random}\nfirewall:\n  ports:\n    - {port: 443, reason: web}\n    - {port: 53, proto: udp, reason: dns}\n" +
		"updates: {automatic: \"nope\"}\nrecipes: [fail2ban]\nareas: [deploy]\n"
	rep, v, err := Parse([]byte(data), Options{Setup: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Fits() || v.Updates != nil {
		t.Fatalf("the invalid entry has no values: %+v", v.Updates)
	}
	checkAdmin(t, v.Admin)
	if v.SSH == nil || !v.SSH.Harden || !v.SSH.Random || v.SSH.Port != 0 || len(v.Recipes) != 1 || len(v.Areas) != 1 {
		t.Fatalf("ssh %+v, lists %v %v", v.SSH, v.Recipes, v.Areas)
	}
	if v.Firewall == nil || len(v.Firewall.Ports) != 2 || v.Firewall.Ports[0].Proto != "tcp" || v.Firewall.Ports[1].Proto != "udp" {
		t.Fatalf("firewall %+v", v.Firewall)
	}
	noSecret(t, v, key)
}

func noSecret(t *testing.T, v Values, key string) {
	t.Helper()
	for _, f := range []string{"%v", "%+v", "%#v"} {
		if s := fmt.Sprintf(f, v) + fmt.Sprintf(f, *v.Admin); strings.Contains(s, "demo-secret-pw-7") || strings.Contains(s, key) {
			t.Fatalf("%s shows a secret: %s", f, s)
		}
	}
}

func TestParseWithoutSetupDropsThePasswordEntry(t *testing.T) {
	data := "format: 1\nadmin:\n  user: ops\n  keys: [\"" + testKey(t) + "\"]\n  password: x\n"
	if _, v, err := Parse([]byte(data), Options{}); err != nil || v.Admin != nil {
		t.Fatalf("%v %+v", err, v.Admin)
	}
}

func checkAdmin(t *testing.T, a *Admin) {
	t.Helper()
	if a == nil || a.User != "ops" || string(a.Password) != "demo-secret-pw-7" || len(a.Keys) != 1 {
		t.Fatalf("admin %+v", a)
	}
}
