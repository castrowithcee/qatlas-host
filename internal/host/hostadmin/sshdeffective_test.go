package hostadmin

import "testing"

func TestParseSSHEffective(t *testing.T) {
	out := []byte("port 22\npasswordauthentication no\nkbdinteractiveauthentication no\npermitrootlogin no\npubkeyauthentication yes\n")
	if e := ParseSSHEffective(out); !e.Hardened() {
		t.Fatalf("%+v", e)
	}
	for _, bad := range []string{"permitrootlogin prohibit-password", "passwordauthentication yes", "pubkeyauthentication no", ""} {
		e := ParseSSHEffective([]byte("passwordauthentication no\nkbdinteractiveauthentication no\npermitrootlogin no\npubkeyauthentication yes\n" + bad + "\n"))
		if bad != "" && e.Hardened() {
			t.Errorf("%q counted as hardened", bad)
		}
	}
	if ParseSSHEffective(nil).Hardened() {
		t.Error("empty output counted as hardened")
	}
}

func TestParseSSHEffectivePorts(t *testing.T) {
	e := ParseSSHEffective([]byte("port 22\nport 2222\nport nonsense\nlistenaddress 0.0.0.0:22\n"))
	if len(e.Ports) != 2 || e.Ports[0] != 22 || e.Ports[1] != 2222 {
		t.Fatalf("ports %v", e.Ports)
	}
	for ports, want := range map[string]bool{"": false, "port 22\n": false, "port 2222\n": true, "port 22\nport 2222\n": true} {
		if got := ParseSSHEffective([]byte(ports)).PortChanged(); got != want {
			t.Errorf("%q: changed %v", ports, got)
		}
	}
}
