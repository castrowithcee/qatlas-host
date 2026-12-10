package routes

import "testing"

func TestGatewayOf(t *testing.T) {
	for in, want := range map[string]string{"10.213.42.0/24": "10.213.42.1", "192.0.2.77/28": "192.0.2.65"} {
		if got, err := GatewayOf(in); err != nil || got != want {
			t.Errorf("GatewayOf(%s) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "10.0.0.1", "2001:db8::/32", "192.0.2.0/31", "x/24"} {
		if got, err := GatewayOf(bad); err == nil {
			t.Errorf("GatewayOf(%q) = %q, want an error", bad, got)
		}
	}
	if g, err := ProxyGateway(); err != nil || g != "10.213.42.1" {
		t.Errorf("ProxyGateway = %q, %v", g, err)
	}
}
