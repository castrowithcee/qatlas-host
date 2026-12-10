package vpndetect

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// key is an invented WireGuard key made at run time.
func key() string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	return base64.StdEncoding.EncodeToString(raw)
}

type demoHost struct {
	fs     fstest.MapFS
	priv   string
	psk    string
	peer   string
	unit   string
	netb   recipe.NetbirdStatus
	tailsc recipe.TailscaleStatus
}

func newDemoHost() *demoHost {
	h := &demoHost{fs: fstest.MapFS{}, priv: key(), psk: key(), peer: key(), netb: recipe.NetbirdStatus{State: recipe.NetbirdAbsent},
		tailsc: recipe.TailscaleStatus{State: recipe.TailscaleNotInstalled}}
	for _, name := range []string{"wg0", "wt0", "eth0"} {
		h.fs["sys/class/net/"+name+"/uevent"] = &fstest.MapFile{Data: []byte("INTERFACE=" + name + "\nDEVTYPE=wireguard\n")}
	}
	h.fs["sys/class/net/eth0/uevent"].Data = []byte("INTERFACE=eth0\n")
	h.fs["etc/wireguard/wg0.conf"] = &fstest.MapFile{Data: []byte("[Interface]\nAddress = 10.99.0.1/24\nListenPort = 51820\nPrivateKey = " + h.priv +
		"\n\n[Peer]\nPublicKey = " + h.peer + "\nPresharedKey = " + h.psk + "\nAllowedIPs = 10.99.0.2/32\n")}
	h.fs["etc/wireguard/office.conf"] = &fstest.MapFile{Data: []byte("[Interface]\nAddress = fd00::1/64\nPrivateKey = " + key() + "\n")}
	return h
}

func (h *demoHost) source(root bool) Source {
	pub, _ := vpnhub.PublicKey(h.priv)
	return Source{FS: h.fs, Root: root,
		Addresses: func(string) ([]netip.Prefix, error) {
			return []netip.Prefix{netip.MustParsePrefix("10.99.0.1/24")}, nil
		},
		WGDump: func(context.Context) ([]byte, error) {
			return []byte(fmt.Sprintf("wg0\t%s\t%s\t51820\toff\nwg0\t%s\t%s\t198.51.100.7:40000\t10.99.0.2/32\t1700000000\t1\t2\toff\n",
				h.priv, pub, h.peer, h.psk)), nil
		},
		Netbird:   func() (recipe.NetbirdStatus, error) { return h.netb, nil },
		Tailscale: func(context.Context) (recipe.TailscaleStatus, error) { return h.tailsc, nil },
		Unit:      func(context.Context, string) (string, error) { return h.unit, nil },
	}
}

func TestDetectWireGuardWithRoot(t *testing.T) {
	h := newDemoHost()
	r := Detect(t.Context(), h.source(true))
	if len(r.WireGuard) != 2 || r.WireGuard[0].Name != "office" || r.WireGuard[1].Name != "wg0" {
		t.Fatalf("%+v", r.WireGuard)
	}
	office, wg := r.WireGuard[0], r.WireGuard[1]
	if office.Up || office.Takeover != nil || !strings.Contains(office.Reason, "no IPv4") {
		t.Errorf("office %+v", office)
	}
	if !wg.Up || wg.Role != vpnhub.RoleHub || wg.Takeover == nil || wg.ListenPort != 51820 || len(wg.Peers) != 1 {
		t.Fatalf("wg0 %+v", wg)
	}
	assertNoKeys(t, h, r)
	if len(r.Others) != 0 {
		t.Errorf("others %+v", r.Others)
	}
}

func assertNoKeys(t *testing.T, h *demoHost, r Report) {
	t.Helper()
	if p := r.WireGuard[1].Peers[0]; p.PublicKey != h.peer || p.Endpoint != "198.51.100.7:40000" || p.LastContact != 1700000000 {
		t.Errorf("peer %+v", p)
	}
	if got := fmt.Sprintf("%+v", r); strings.Contains(got, h.priv) || strings.Contains(got, h.psk) {
		t.Error("the report holds a private or preshared key")
	}
}

func TestDetectWithoutRootShowsTheInterfacesOnly(t *testing.T) {
	src := newDemoHost().source(false)
	src.WGDump = func(context.Context) ([]byte, error) { t.Fatal("wg ran without root"); return nil, nil }
	r := Detect(t.Context(), src)
	if len(r.WireGuard) != 1 || r.WireGuard[0].Config || !strings.Contains(r.WireGuard[0].Problem, "needs root") || len(r.WireGuard[0].Addresses) != 1 {
		t.Fatalf("%+v", r.WireGuard)
	}
}

func TestDetectOtherVPNs(t *testing.T) {
	h := newDemoHost()
	h.netb = recipe.NetbirdStatus{State: recipe.NetbirdConnected, Addresses: []netip.Addr{netip.MustParseAddr("100.70.0.5")}}
	h.tailsc = recipe.TailscaleStatus{State: recipe.TailscaleConnected, Name: "web-1.example.ts.net", Network: "example.org"}
	h.unit = "active"
	h.fs["proc/412/comm"] = &fstest.MapFile{Data: []byte("headscale\n")}
	h.fs["proc/412/cgroup"] = &fstest.MapFile{Data: []byte("0::/system.slice/docker-1234.scope\n")}
	h.fs["etc/headscale/config.yaml"] = &fstest.MapFile{Data: []byte("server_url: https://hs.example.org\nlisten_addr: 0.0.0.0:8080\n")}
	r := Detect(t.Context(), h.source(false))
	if len(r.Others) != 3 {
		t.Fatalf("%+v", r.Others)
	}
	if nb := r.Others[0]; nb.Kind != "netbird" || nb.State != "connected" || !strings.Contains(nb.Detail, "without qhost") {
		t.Errorf("netbird %+v", nb)
	}
	if ts := r.Others[1]; ts.Kind != "tailscale" || !strings.Contains(ts.Detail, "web-1.example.ts.net") {
		t.Errorf("tailscale %+v", ts)
	}
	if hs := r.Others[2]; hs.State != "running" || !strings.Contains(hs.Detail, "container") || !strings.Contains(hs.Detail, "0.0.0.0:8080") {
		t.Errorf("headscale %+v", hs)
	}
	for _, w := range r.WireGuard {
		if w.Name == recipe.NetbirdInterface {
			t.Error("the interface of NetBird is listed as WireGuard")
		}
	}
	src := h.source(false)
	src.Tailscale = func(context.Context) (recipe.TailscaleStatus, error) {
		return recipe.TailscaleStatus{}, errors.New("demo failure")
	}
	if r := Detect(t.Context(), src); r.Others[1].State != "unknown" {
		t.Errorf("a failed read: %+v", r.Others[1])
	}
}

func TestDetectNamesUnsavedPeers(t *testing.T) {
	h := newDemoHost()
	src := h.source(true)
	dump := src.WGDump
	src.WGDump = func(ctx context.Context) ([]byte, error) {
		out, _ := dump(ctx)
		return append(out, []byte("wg0\t"+key()+"\t(none)\t(none)\t10.99.0.9/32\t0\t0\t0\toff\n")...), nil
	}
	wg := WireGuards(t.Context(), src)[1]
	if wg.Takeover != nil || !strings.Contains(wg.Reason, "wg-quick save wg0") || len(wg.Peers) != 2 {
		t.Fatalf("%+v", wg)
	}
}
