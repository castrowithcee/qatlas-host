package vpnhub

import (
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

// newPrivateKey is an invented private key made at run time, never kept in the repository.
func newPrivateKey(t *testing.T) string {
	t.Helper()
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func hubConfig(priv string, peers ...string) string {
	out := "# made by hand\n[Interface]\nAddress = 10.99.0.1/24\nListenPort = 51820\nPrivateKey = " + priv + "\nMTU = 1420\n"
	for i, k := range peers {
		out += "\n[Peer]  # laptop\nPublicKey = " + k + "\nPresharedKey = " + k + "\nAllowedIPs = 10.99.0." + string(rune('2'+i)) + "/32\n"
	}
	return out
}

func memberConfig(priv, hub, endpoint, allowed string) string {
	return "[Interface]\nPrivateKey = " + priv + "\nAddress = 10.99.0.5/24\n\n[Peer]\nPublicKey = " + hub + "\nEndpoint = " + endpoint +
		"\nAllowedIPs = " + allowed + "\nPersistentKeepalive = 25\n"
}

func TestTakeoverOfAHub(t *testing.T) {
	priv := newPrivateKey(t)
	c, err := ParseWGConfig([]byte(hubConfig(priv, demoKey(1), demoKey(2))))
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := PublicKey(priv)
	if c.PublicKey != pub || c.Role() != RoleHub || len(c.Peers) != 2 || c.Peers[1].AllowedIPs[0].String() != "10.99.0.3/32" {
		t.Fatalf("%+v", c)
	}
	assertHubState(t, c, priv, pub)
}

func assertHubState(t *testing.T, c WGConfig, priv, pub string) {
	t.Helper()
	tk, err := CheckTakeover(c)
	if err != nil || tk.Network.String() != "10.99.0.0/24" || tk.Port != 51820 || len(tk.Members) != 2 || tk.Members[0].Name != "peer-10-99-0-2" {
		t.Fatalf("%+v %v", tk, err)
	}
	data, err := tk.HubState("vpn.example.org", false, time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	st, err := ParseState(data)
	if err != nil || st.Hub.PublicKey != pub || st.Hub.Address != "10.99.0.1" || st.Members[1].PublicKey != demoKey(2) {
		t.Fatalf("%s: %v", data, err)
	}
	if strings.Contains(string(data), priv) {
		t.Fatal("the state holds the private key")
	}
}

func TestTakeoverOfAMember(t *testing.T) {
	c, err := ParseWGConfig([]byte(memberConfig(newPrivateKey(t), demoKey(0), "VPN.example.org:51999", "10.99.0.0/24")))
	if err != nil {
		t.Fatal(err)
	}
	tk, err := CheckTakeover(c)
	if err != nil || tk.Role != RoleMember || tk.HubDNSName != "vpn.example.org" || tk.HubPort != 51999 || tk.HubKey != demoKey(0) {
		t.Fatalf("%+v %v", tk, err)
	}
	data, _ := tk.MemberState().Marshal()
	st, err := ParseState(data)
	if err != nil || !st.Membership.TakenOver() || st.Membership.Address != "10.99.0.5/24" {
		t.Fatalf("%s: %v", data, err)
	}
}

func TestTakeoverRefusesWhatDoesNotFit(t *testing.T) {
	priv := newPrivateKey(t)
	hub := hubConfig(priv, demoKey(1))
	cases := map[string]struct{ conf, want string }{
		"ipv6 only":       {strings.Replace(hub, "10.99.0.1/24", "fd00::1/64", 1), "no IPv4 address"},
		"two addresses":   {strings.Replace(hub, "10.99.0.1/24", "10.99.0.1/24, fd00::1/64", 1), "2 addresses"},
		"public network":  {strings.ReplaceAll(hub, "10.99.0.", "8.8.8."), "not a private network"},
		"no listen port":  {strings.Replace(hub, "ListenPort = 51820\n", "", 1), "no ListenPort"},
		"not first":       {strings.Replace(hub, "10.99.0.1/24", "10.99.0.9/24", 1), "first address"},
		"wide peer":       {strings.Replace(hub, "10.99.0.2/32", "10.99.0.0/24", 1), "exactly one address"},
		"post up":         {strings.Replace(hub, "MTU = 1420", "PostUp = iptables -A FORWARD -i %i -j ACCEPT", 1), "PostUp"},
		"two endpoints":   {hub + "Endpoint = a.example.org:51820\n\n[Peer]\nPublicKey = " + demoKey(3) + "\nEndpoint = b.example.org:1\nAllowedIPs = 10.99.0.9/32\n", "endpoint"},
		"ip endpoint":     {memberConfig(priv, demoKey(0), "203.0.113.9:51820", "10.99.0.0/24"), "not a DNS name"},
		"member narrower": {memberConfig(priv, demoKey(0), "vpn.example.org:51820", "10.99.0.1/32"), "exactly the network"},
		"no private key":  {strings.Replace(hub, "PrivateKey = "+priv+"\n", "", 1), "no private key"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cfg, err := ParseWGConfig([]byte(c.conf))
			if err == nil {
				_, err = CheckTakeover(cfg)
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err %v, want %q", err, c.want)
			}
		})
	}
}

func TestParseWGConfigIsStrictAndNeverEchoesALine(t *testing.T) {
	priv := newPrivateKey(t)
	hub := hubConfig(priv, demoKey(1))
	for name, conf := range map[string]string{
		"key with garbage": strings.Replace(hub, "PrivateKey = "+priv, "PrivateKey = "+priv+" "+priv, 1),
		"unknown setting":  strings.Replace(hub, "MTU = 1420", "Secret = "+priv, 1),
		"unknown section":  hub + "[" + priv + "]\n",
		"no section":       "PrivateKey = " + priv + "\n",
		"bad peer key":     strings.Replace(hub, "PublicKey = "+demoKey(1), "PublicKey = "+priv[:20], 1),
		"no peer key":      hub + "\n[Peer]\nAllowedIPs = 10.99.0.7/32\n",
		"same peer twice":  hub + "\n[Peer]\nPublicKey = " + demoKey(1) + "\nAllowedIPs = 10.99.0.7/32\n",
		"bad endpoint":     hub + "Endpoint = vpn.example.org\n",
		"too large":        hub + strings.Repeat("#", MaxForeignConfig),
	} {
		if _, err := ParseWGConfig([]byte(conf)); err == nil || strings.Contains(err.Error(), priv) || strings.Contains(err.Error(), priv[:20]) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestInterfaceNames(t *testing.T) {
	for _, ok := range []string{"wg0", "wg_home", "office.vpn", "a"} {
		if CheckInterfaceName(ok) != nil {
			t.Errorf("%q refused", ok)
		}
	}
	for _, bad := range []string{"", "-wg0", ".wg", "wg 0", "wg/0", "a234567890123456", "../x"} {
		if CheckInterfaceName(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if !strings.HasSuffix(UnitOf("wg0"), "@wg0.service") || UnitOf(Interface) != Unit || ConfigPathOf(Interface) != ConfigPath {
		t.Error("unit or path of an interface")
	}
}

func TestLivePeersMustBeInTheConfiguration(t *testing.T) {
	priv, psk := newPrivateKey(t), newPrivateKey(t)
	pub, _ := PublicKey(priv)
	dump := priv + "\t" + pub + "\t51820\toff\n" + demoKey(1) + "\t" + psk + "\t(none)\t10.99.0.2/32\t0\t0\t0\toff\n" +
		demoKey(3) + "\t(none)\t198.51.100.7:4000\t10.99.0.9/32\t0\t0\t0\toff\n"
	live := LivePeerKeys([]byte(dump))
	if strings.Join(live, ",") != demoKey(1)+","+demoKey(3) {
		t.Fatalf("live %v", live)
	}
	c, _ := ParseWGConfig([]byte(hubConfig(priv, demoKey(1))))
	tk, _ := CheckTakeover(c)
	if err := tk.CheckLivePeers("wg0", live[:1]); err != nil {
		t.Errorf("saved peers refused: %v", err)
	}
	if err := tk.CheckLivePeers("wg0", live); err == nil || !strings.Contains(err.Error(), "1 peers") || strings.Contains(err.Error(), demoKey(3)) {
		t.Errorf("an unsaved peer: %v", err)
	}
	data, _ := tk.HubState("vpn.example.org", true, time.Now()).Marshal()
	if st, err := ParseState(data); err != nil || !st.Hub.PortKept {
		t.Errorf("port kept: %v %+v", err, st.Hub)
	}
}
