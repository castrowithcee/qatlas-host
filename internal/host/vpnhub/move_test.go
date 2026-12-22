package vpnhub

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"
)

// newKey makes a WireGuard key pair at run time: no key is kept in the repository.
func newKey(t *testing.T) (private, public string) {
	t.Helper()
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	private = base64.StdEncoding.EncodeToString(raw)
	public, err := PublicKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return private, public
}

func hubWithMembers(t *testing.T) (State, string) {
	t.Helper()
	s, _ := ParseSettings("vpn.example.org", "", "")
	hub := NewHub(s)
	private, public := newKey(t)
	hub.PublicKey = public
	joined := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	var members []Member
	for i, m := range []Member{{Name: "web-1"}, {Name: "phone", Device: true}, {Name: "laptop", Device: true, Internet: true}} {
		_, m.PublicKey = newKey(t)
		m.Address, m.Joined = "10.99.0."+string(rune('2'+i)), joined
		members = append(members, m)
	}
	return State{Format: Format, Hub: &hub, Members: members, Invites: []Invite{{ID: "0123456789abcdef", Name: "db-1", Address: "10.99.0.9", Expires: joined}}}, private
}

const testPassword = "a long made-up password"

func TestMoveRoundTripKeepsKeyAndEveryMember(t *testing.T) {
	st, private := hubWithMembers(t)
	m, err := NewMove(st, private)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := SealMove(m, []byte(testPassword))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(pkg), MovePrefix) || strings.Contains(string(pkg), private) || strings.Count(string(pkg), "\n") != 1 {
		t.Fatalf("package %.60s", pkg)
	}
	got, err := OpenMove(pkg, []byte(testPassword))
	if err != nil {
		t.Fatal(err)
	}
	if got.PrivateKey != private || got.DNSName != "vpn.example.org" || got.Network != DefaultNetwork || got.Port != DefaultPort || !slices.Equal(got.Members, st.Members) {
		t.Errorf("round trip %+v", got)
	}
	checkMoveState(t, got, st)
	checkMoveConfig(t, got, st)
}

func checkMoveState(t *testing.T, got Move, st State) {
	t.Helper()
	if h, d, i := got.Counts(); h != 1 || d != 2 || i != 1 {
		t.Errorf("counts %d %d %d", h, d, i)
	}
	newState, err := got.State()
	if err != nil || newState.Hub.PublicKey != st.Hub.PublicKey || len(newState.Invites) != 0 {
		t.Errorf("state %+v %v", newState, err)
	}
}

// checkMoveConfig says the configuration of the new hub has the key, the port, every peer and, for a device with internet, NAT.
func checkMoveConfig(t *testing.T, got Move, st State) {
	t.Helper()
	private := got.PrivateKey
	conf, err := got.Config(true)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range append([]string{"PrivateKey = " + private, "ListenPort = 51820"}, func() (l []string) {
		for _, m := range st.Members {
			l = append(l, "PublicKey = "+m.PublicKey, "AllowedIPs = "+m.Address+"/32")
		}
		return
	}()...) {
		if !strings.Contains(string(conf), want) {
			t.Errorf("configuration lacks %q", want)
		}
	}
	if !HasNAT(conf, netip.MustParsePrefix(DefaultNetwork)) {
		t.Error("a device with internet needs the NAT lines")
	}
}

func TestMoveRefusesAWrongPasswordAndAChangedPackage(t *testing.T) {
	st, private := hubWithMembers(t)
	m, _ := NewMove(st, private)
	pkg, _ := SealMove(m, []byte(testPassword))
	if _, err := OpenMove(pkg, []byte("another made-up password")); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("wrong password: %v", err)
	}
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(strings.TrimPrefix(string(pkg), MovePrefix)))
	for name, at := range map[string]int{"iterations": 4, "salt": 8, "body": len(raw) - 3} {
		changed := slices.Clone(raw)
		changed[at] ^= 1
		if _, err := OpenMove([]byte(MovePrefix+base64.StdEncoding.EncodeToString(changed)), []byte(testPassword)); err == nil {
			t.Errorf("a package with changed %s opened", name)
		}
	}
	for _, bad := range []string{"", "x", MovePrefix, MovePrefix + "!!!", MovePrefix + base64.StdEncoding.EncodeToString(make([]byte, 60))} {
		if _, err := OpenMove([]byte(bad), []byte(testPassword)); err == nil {
			t.Errorf("%q opened", bad)
		}
	}
	// a package that asks for far too many iterations is refused before any work
	raw[1], raw[2], raw[3], raw[4] = 0xff, 0xff, 0xff, 0xff
	if _, err := OpenMove([]byte(MovePrefix+base64.StdEncoding.EncodeToString(raw)), []byte(testPassword)); err == nil || errors.Is(err, ErrWrongPassword) {
		t.Errorf("iterations: %v", err)
	}
}

func TestMoveRefusesAShortPasswordAndAHostThatIsNoHub(t *testing.T) {
	st, private := hubWithMembers(t)
	m, _ := NewMove(st, private)
	if _, err := SealMove(m, []byte("short")); err == nil {
		t.Error("a short password was accepted")
	}
	if _, err := NewMove(State{Format: Format}, private); err == nil {
		t.Error("a host without a hub made a package")
	}
	if _, err := NewMove(st, "not a key"); err == nil {
		t.Error("a package with no key")
	}
	st.Members[0].Address = "192.168.1.5"
	if _, err := NewMove(st, private); err == nil {
		t.Error("a member outside the network")
	}
}
