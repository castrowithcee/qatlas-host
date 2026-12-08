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
