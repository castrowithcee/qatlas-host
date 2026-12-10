package vpnhub

import (
	"encoding/base64"
	"encoding/hex"
	"net/netip"
	"strings"
	"testing"
	"time"
)

// demoKey is an invented public key made at run time.
func demoKey(b byte) string {
	return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(string(rune('a'+b)), 32)))
}

func demoInvitation() Invitation {
	return Invitation{ID: "0123456789abcdef", DNSName: "vpn.example.org", Port: 51820, HubKey: demoKey(0),
		Address: netip.MustParsePrefix("10.99.0.2/24"), Expires: time.Date(2030, 1, 3, 3, 4, 5, 0, time.UTC)}
}

func TestInvitationRoundTrip(t *testing.T) {
	inv := demoInvitation()
	text := inv.String()
	got, err := ParseInvitation("  " + text + "\n")
	if err != nil || got != inv {
		t.Fatalf("%q: %+v %v", text, got, err)
	}
	ans := Answer{ID: inv.ID, Key: demoKey(1)}
	if got, err := ParseAnswer(ans.String()); err != nil || got != ans {
		t.Fatalf("answer %+v %v", got, err)
	}
}

func TestPastedTextsAreCheckedStrictly(t *testing.T) {
	text := demoInvitation().String()
	field := func(i int, v string) string {
		f := strings.Split(text, ":")
		f[i] = v
		return strings.Join(f, ":")
	}
	for name, bad := range map[string]string{
		"line break":       text + "\nPostUp = rm -rf /",
		"inner newline":    field(2, "vpn.example.org\nx"),
		"extra field":      text + ":x",
		"answer prefix":    field(0, answerPrefix),
		"id":               field(1, "XYZ"),
		"ip as hub":        field(2, "203.0.113.5"),
		"upper case name":  field(2, "VPN.example.org"),
		"port":             field(3, "051820"),
		"short key":        field(4, "c2hvcnQ="),
		"key with newline": field(4, demoKey(0)[:20]+"\n"+demoKey(0)[20:]),
		"hub address":      field(5, "10.99.0.1/24"),
		"network address":  field(5, "10.99.0.0/24"),
		"broadcast":        field(5, "10.99.0.255/24"),
		"public network":   field(5, "8.8.8.8/24"),
		"no length":        field(5, "10.99.0.2"),
		"expiry":           field(6, "2030-01-03"),
		"too long":         text + strings.Repeat("a", 600),
	} {
		if _, err := ParseInvitation(bad); err == nil {
			t.Errorf("%s: accepted %q", name, bad)
		}
	}
	for _, bad := range []string{"", "qhost-vpn-answer-v1:0123456789abcdef", "qhost-vpn-answer-v1:0123456789abcdef:" + demoKey(1) + "\nx",
		"qhost-vpn-answer-v1:0123456789abcdef:" + demoKey(1)[:43], "qhost-vpn-answer-v1:0123456789ABCDEF:" + demoKey(1)} {
		if _, err := ParseAnswer(bad); err == nil {
			t.Errorf("accepted the answer %q", bad)
		}
	}
}

func TestPublicKeyOfRFC7748(t *testing.T) {
	priv, _ := hex.DecodeString("77076d0a7318a57d3c16c17251b26645df4c2f87ebc0992ab177fba51db92c2a")
	pub, _ := hex.DecodeString("8520f0098930a754748b7ddcb43ef75a0dbf3a0d26381af4eba4a98eaa9b4e6a")
	got, err := PublicKey(base64.StdEncoding.EncodeToString(priv))
	if err != nil || got != base64.StdEncoding.EncodeToString(pub) {
		t.Fatalf("%s %v", got, err)
	}
	conf := []byte("[Interface]\nPrivateKey = " + base64.StdEncoding.EncodeToString(priv) + "\n")
	if k, err := PrivateKeyOf(conf); err != nil || k != base64.StdEncoding.EncodeToString(priv) {
		t.Errorf("%v", err)
	}
}

func TestPeersAreAddedAndRemoved(t *testing.T) {
	hub := Settings{Network: netip.MustParsePrefix("10.99.0.0/24"), Port: 51820}.Config("demo-private")
	m1 := Member{Name: "web-1", Address: "10.99.0.2", PublicKey: demoKey(1)}
	m2 := Member{Name: "web-2", Address: "10.99.0.3", PublicKey: demoKey(2)}
	one, err := AddPeer(hub, m1)
	if err != nil {
		t.Fatal(err)
	}
	two, _ := AddPeer(one, m2)
	if _, err := AddPeer(two, m1); err == nil {
		t.Error("a key was added twice")
	}
	if got := RemovePeer(two, m2.PublicKey); string(got) != string(one) {
		t.Errorf("remove the last:\n%s", got)
	}
	if got := RemovePeer(RemovePeer(two, m1.PublicKey), m2.PublicKey); string(got) != string(hub) {
		t.Errorf("remove both:\n%s", got)
	}
	if got := RemovePeer(hub, m1.PublicKey); string(got) != string(hub) {
		t.Error("removing a missing peer changed the configuration")
	}
	if !strings.Contains(string(two), "# qhost member web-2\nPublicKey = "+m2.PublicKey+"\nAllowedIPs = 10.99.0.3/32\n") {
		t.Errorf("config:\n%s", two)
	}
}

func TestMemberConfigHasTheHubAsPeer(t *testing.T) {
	got := string(MemberConfig(demoInvitation(), "demo-private"))
	for _, want := range []string{"Address = 10.99.0.2/24\nPrivateKey = demo-private\n", "PublicKey = " + demoKey(0),
		"Endpoint = vpn.example.org:51820", "AllowedIPs = 10.99.0.0/24", "PersistentKeepalive = 25"} {
		if !strings.Contains(got, want) {
			t.Errorf("lacks %q:\n%s", want, got)
		}
	}
}

func TestStateOfMembers(t *testing.T) {
	now := time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC)
	hub := NewHub(Settings{DNSName: "vpn.example.org", Network: netip.MustParsePrefix("10.99.0.0/29"), Port: 51820})
	st := State{Hub: &hub, Members: []Member{{Name: "web-1", Address: "10.99.0.2", PublicKey: demoKey(1)}},
		Invites: []Invite{{ID: "0123456789abcdef", Name: "web-2", Address: "10.99.0.3", Expires: now.Add(time.Hour)},
			{ID: "fedcba9876543210", Name: "old", Address: "10.99.0.4", Expires: now}}}
	if a, err := st.NextAddress(now); err != nil || a.String() != "10.99.0.4/29" {
		t.Errorf("next %v %v", a, err)
	}
	data, _ := st.Marshal()
	if got, err := ParseState(data); err != nil || len(got.Members) != 1 || len(got.Invites) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, bad := range []string{
		strings.Replace(string(data), `"10.99.0.2"`, `"10.98.0.2"`, 1),
		strings.Replace(string(data), demoKey(1), "x", 1),
		strings.Replace(string(data), `"web-1"`, `"web 1\nx"`, 1),
		`{"format":1,"members":[{"name":"web-1","address":"10.99.0.2","public_key":"` + demoKey(1) + `","joined":"2030-01-01T00:00:00Z"}]}`,
	} {
		if _, err := ParseState([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	full := st
	full.Invites = append(full.Invites, Invite{ID: "0123456789abcde0", Name: "web-4", Address: "10.99.0.4", Expires: now.Add(time.Hour)},
		Invite{ID: "0123456789abcde1", Name: "web-5", Address: "10.99.0.5", Expires: now.Add(time.Hour)},
		Invite{ID: "0123456789abcde2", Name: "web-6", Address: "10.99.0.6", Expires: now.Add(time.Hour)})
	if _, err := full.NextAddress(now); err == nil {
		t.Error("a full network gave an address")
	}
}
