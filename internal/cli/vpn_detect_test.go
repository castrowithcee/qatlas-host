package cli

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/netip"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/vpndetect"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// useVPNDetect makes the VPNs of the host invented ones: the hub wg0, the member home and office with IPv6 only. The
// private keys are made at run time and returned.
func useVPNDetect(t *testing.T) []string {
	t.Helper()
	var keys []string
	priv := func() string {
		raw := make([]byte, 32)
		_, _ = rand.Read(raw)
		keys = append(keys, base64.StdEncoding.EncodeToString(raw))
		return keys[len(keys)-1]
	}
	fsys := fstest.MapFS{
		"sys/class/net/wg0/uevent": {Data: []byte("DEVTYPE=wireguard\n")},
		"etc/wireguard/wg0.conf": {Data: []byte("[Interface]\nAddress = 10.99.0.1/24\nListenPort = 51820\nPrivateKey = " + priv() +
			"\n[Peer]\nPublicKey = " + vpnDemoKey("p") + "\nAllowedIPs = 10.99.0.2/32\n")},
		"etc/wireguard/home.conf": {Data: []byte("[Interface]\nAddress = 10.50.0.4/24\nPrivateKey = " + priv() + "\n[Peer]\nPublicKey = " +
			vpnDemoKey("h") + "\nEndpoint = vpn.example.org:51820\nAllowedIPs = 10.50.0.0/24\n")},
		"etc/wireguard/office.conf": {Data: []byte("[Interface]\nAddress = fd00::1/64\nListenPort = 51821\nPrivateKey = " + priv() + "\n")},
	}
	old := vpnDetectSource
	t.Cleanup(func() { vpnDetectSource = old })
	vpnDetectSource = func(root bool) vpndetect.Source {
		return vpndetect.Source{FS: fsys, Root: root,
			Addresses: func(string) ([]netip.Prefix, error) {
				return []netip.Prefix{netip.MustParsePrefix("10.99.0.1/24")}, nil
			},
			Netbird: func() (recipe.NetbirdStatus, error) { return recipe.NetbirdStatus{State: recipe.NetbirdAbsent}, nil },
			Tailscale: func(context.Context) (recipe.TailscaleStatus, error) {
				return recipe.TailscaleStatus{State: recipe.TailscaleConnected, Name: "web-1.example.ts.net"}, nil
			},
			Unit: func(context.Context, string) (string, error) { return "", nil },
		}
	}
	return keys
}

func TestVPNDetectShowsTheVPNsWithoutKeys(t *testing.T) {
	useVPNFixture(t, true, "")
	keys := useVPNDetect(t)
	code, out, _ := run(t, "vpn", "detect", "--output", "json")
	m := decode(t, out)
	wg, _ := m["wireguard"].([]any)
	if code != 0 || m["root"] != true || len(wg) != 3 || len(m["other_vpns"].([]any)) != 1 {
		t.Fatalf("code %d, out %s", code, out)
	}
	if !strings.Contains(out, "sudo qhost vpn take-over wg0 --dns-name") || !strings.Contains(out, "no IPv4 address") {
		t.Errorf("out %s", out)
	}
	_, text, _ := run(t, "vpn", "detect")
	for _, k := range keys {
		if strings.Contains(out+text, k) {
			t.Fatal("a private key is in the output")
		}
	}
	hostEnv.euid = func() int { return 1000 }
	_, out, _ = run(t, "vpn", "detect", "--output", "json")
	if m := decode(t, out); m["root"] != false || len(m["wireguard"].([]any)) != 1 || !strings.Contains(out, "needs root") {
		t.Errorf("without root: %s", out)
	}
}

func TestVPNTakeOverChecksTheInterfaceAndRunsTheAction(t *testing.T) {
	f := useVPNFixture(t, true, "")
	useVPNDetect(t)
	for args, want := range map[string]string{
		"wg0":                             "--dns-name",
		"home --dns-name vpn.example.org": "takes no --dns-name",
		"office":                          "no IPv4 address",
		"wg9":                             "no WireGuard interface",
		"wg0 --dns-name 203.0.113.9":      "IP address",
	} {
		if code, _, errOut := run(t, append([]string{"vpn", "take-over"}, strings.Fields(args)...)...); code == 0 || !strings.Contains(errOut, want) {
			t.Errorf("%s: code %d, stderr %q", args, code, errOut)
		}
	}
	code, _, errOut := run(t, "vpn", "take-over", "wg0", "--dns-name", "vpn.example.org")
	if code != 2 || !strings.Contains(errOut, "vpn.take-over wg0 vpn.example.org 10.99.0.0/24 51820") || len(f.w.calls) != 0 {
		t.Fatalf("preview: %d %q", code, errOut)
	}
	if code, _, _ := run(t, "vpn", "take-over", "home", "--confirm"); code != 0 || strings.Join(f.w.calls, ",") != "demo-vpn.take-over" {
		t.Fatalf("member: %d %v", code, f.w.calls)
	}
}
