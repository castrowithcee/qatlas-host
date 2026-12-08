package recipe

import "testing"

func TestCheckServerURL(t *testing.T) {
	for _, ok := range []string{"https://headscale.example.org", "https://headscale.example.org/", "https://hs.example.org:8443", "https://100.64.0.1", "https://[2001:db8::1]:8443"} {
		if err := CheckServerURL(ok); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"http://hs.example.org", "hs.example.org", "https://", "https://u:p@hs.example.org", "https://hs.example.org/a",
		"https://hs.example.org?x=1", "https://hs.example.org#x", "https://hs.example.org --x", "https://hs.example.org\n", "https://hs_example.org",
		"-https://hs.example.org", "https:hs.example.org", "https://[zz::1]", "ftp://hs.example.org", "https://hs.example.org:99999999999"} {
		if err := CheckServerURL(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
