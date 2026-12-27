package vpnhub

import (
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// A host joins the network of the hub in three steps: the hub makes an invitation, the new host joins with it and
// shows an answer, and the hub takes the answer. Both texts are one line of printable ASCII, fields split by colons,
// so an admin can read, copy and paste them; neither holds a private key.
//
//	qhost-vpn-invitation-v1:<id>:<dns-name of the hub>:<port>:<public key of the hub>:<address/length>:<expiry>
//	qhost-vpn-answer-v1:<id>:<public key of the member>
const (
	invitationPrefix = "qhost-vpn-invitation-v1"
	answerPrefix     = "qhost-vpn-answer-v1"
	// InviteLifetime is how long an invitation stays valid.
	InviteLifetime = 24 * time.Hour
	// ExpiryLayout is the expiry in an invitation: UTC.
	ExpiryLayout = "20060102150405Z"
	maxPasted    = 512
)

var (
	inviteIDPattern   = regexp.MustCompile(`^[0-9a-f]{16}$`)
	memberNamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$`)
	expiryPattern     = regexp.MustCompile(`^[0-9]{14}Z$`)
)

// Invitation is what a new host needs to join: the hub, its key and the address of the new host.
type Invitation struct {
	ID      string
	DNSName string
	Port    int
	HubKey  string
	// Address is the address of the new host with the length of the network.
	Address netip.Prefix
	Expires time.Time
}

// String is the text the admin pastes on the new host.
func (i Invitation) String() string {
	return strings.Join([]string{invitationPrefix, i.ID, i.DNSName, strconv.Itoa(i.Port), i.HubKey, i.Address.String(),
		i.Expires.UTC().Format(ExpiryLayout)}, ":")
}

// Invitation is the open invitation for name as the hub hands it over.
func (s State) Invitation(name string) (Invitation, bool) {
	for _, i := range s.Invites {
		if s.Hub != nil && i.Name == name {
			n, _ := netip.ParsePrefix(s.Hub.Network)
			a, _ := netip.ParseAddr(i.Address)
			return Invitation{ID: i.ID, DNSName: s.Hub.DNSName, Port: s.Hub.Port, HubKey: s.Hub.PublicKey, Address: netip.PrefixFrom(a, n.Bits()),
				Expires: i.Expires}, true
		}
	}
	return Invitation{}, false
}

// Endpoint is where the member reaches the hub.
func (i Invitation) Endpoint() string { return i.DNSName + ":" + strconv.Itoa(i.Port) }

// ParseInvitation reads a pasted invitation. It is text from outside: every field is checked before it reaches a
// configuration, and anything else than the exact form is refused.
func ParseInvitation(text string) (Invitation, error) {
	f, err := pastedFields(text, invitationPrefix, 7, "an invitation")
	if err != nil {
		return Invitation{}, err
	}
	bad := func(what string) (Invitation, error) {
		return Invitation{}, fmt.Errorf("the invitation holds no valid %s; copy it again from the hub", what)
	}
	inv := Invitation{ID: f[1], HubKey: f[4]}
	if !inviteIDPattern.MatchString(inv.ID) {
		return bad("id")
	}
	if inv.DNSName, err = CheckDNSName(f[2]); err != nil || inv.DNSName != f[2] {
		return bad("DNS name of the hub")
	}
	if inv.Port, err = strconv.Atoi(f[3]); err != nil || inv.Port < 1 || inv.Port > 65535 || strconv.Itoa(inv.Port) != f[3] {
		return bad("port")
	}
	if CheckKey(inv.HubKey) != nil {
		return bad("public key of the hub")
	}
	if inv.Address, err = netip.ParsePrefix(f[5]); err != nil || inv.Address.String() != f[5] || CheckMemberAddress(inv.Address) != nil {
		return bad("address")
	}
	if inv.Expires, err = time.Parse(ExpiryLayout, f[6]); err != nil || !expiryPattern.MatchString(f[6]) {
		return bad("expiry")
	}
	return inv, nil
}

// Answer is what the hub needs to let the member in: which invitation it answers and the public key of the member.
type Answer struct {
	ID  string
	Key string
}

// String is the text the admin pastes on the hub.
func (a Answer) String() string { return answerPrefix + ":" + a.ID + ":" + a.Key }

// ParseAnswer reads a pasted answer; like an invitation it is text from outside and checked field by field.
func ParseAnswer(text string) (Answer, error) {
	f, err := pastedFields(text, answerPrefix, 3, "an answer")
	if err != nil {
		return Answer{}, err
	}
	a := Answer{ID: f[1], Key: f[2]}
	if !inviteIDPattern.MatchString(a.ID) || CheckKey(a.Key) != nil {
		return Answer{}, errors.New("the answer holds no valid id or public key; copy it again from the new host")
	}
	return a, nil
}

func pastedFields(text, prefix string, n int, what string) ([]string, error) {
	text = strings.TrimSpace(text)
	if len(text) > maxPasted {
		return nil, fmt.Errorf("this is not %s of qhost: it is too long", what)
	}
	for _, r := range text {
		if r <= ' ' || r > '~' {
			return nil, fmt.Errorf("this is not %s of qhost: it holds spaces, line breaks or other characters", what)
		}
	}
	f := strings.Split(text, ":")
	if len(f) != n || f[0] != prefix {
		return nil, fmt.Errorf("this is not %s of qhost: it starts with %s: and has %d fields", what, prefix, n)
	}
	return f, nil
}

// CheckKey refuses what is no WireGuard key: 32 bytes in standard base64, written the one way base64 writes them.
func CheckKey(s string) error {
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(raw) != 32 || base64.StdEncoding.EncodeToString(raw) != s {
		return errors.New("not a WireGuard key")
	}
	return nil
}

// PublicKey is the public key of a private WireGuard key.
func PublicKey(private string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(private)
	if err != nil || len(raw) != 32 {
		return "", errors.New("not a private WireGuard key")
	}
	k, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(k.PublicKey().Bytes()), nil
}

// PrivateKeyOf reads the private key from a configuration of the interface.
func PrivateKeyOf(conf []byte) (string, error) {
	for _, line := range strings.Split(string(conf), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && strings.TrimSpace(k) == "PrivateKey" {
			return strings.TrimSpace(v), nil
		}
	}
	return "", errors.New("the configuration holds no private key")
}

// CheckMemberName refuses a name that is not 1 to 32 lowercase letters, digits and inner dashes.
func CheckMemberName(s string) error {
	if !memberNamePattern.MatchString(s) {
		return fmt.Errorf("%q is not a name for a member: use 1 to 32 lowercase letters, digits and dashes, such as web-1", s)
	}
	return nil
}

// CheckMemberAddress refuses an address that is not one a member can have in its network: not the network address,
// not the hub (the first address) and not the broadcast address.
func CheckMemberAddress(p netip.Prefix) error {
	n, err := CheckNetwork(p.Masked().String())
	a := p.Addr()
	if err != nil || !a.Is4() || a == n.Addr() || a == n.Addr().Next() || a == lastAddress(n) {
		return fmt.Errorf("%s is no address of a member", p)
	}
	return nil
}

func lastAddress(n netip.Prefix) netip.Addr {
	b := n.Addr().As4()
	host := uint32(1)<<(32-n.Bits()) - 1
	v := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3]) | host
	return netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
}

// MemberConfig is the configuration of the interface of a member: its address, its private key and the hub as its
// only peer, through which it reaches the whole network.
func MemberConfig(inv Invitation, privateKey string) []byte {
	return []byte(fmt.Sprintf("# Written by qhost for a member of the WireGuard network of the hub %s.\n[Interface]\nAddress = %s\nPrivateKey = %s\n\n"+
		"[Peer]\n# the hub\nPublicKey = %s\nEndpoint = %s\nAllowedIPs = %s\nPersistentKeepalive = 25\n",
		inv.DNSName, inv.Address, privateKey, inv.HubKey, inv.Endpoint(), inv.Address.Masked()))
}

// AddPeer appends the member as a peer to the configuration of the hub. A key that is a peer already is refused.
func AddPeer(conf []byte, m Member) ([]byte, error) {
	if HasPeer(conf, m.PublicKey) {
		return nil, fmt.Errorf("the key of %s is a peer of the hub already", m.Name)
	}
	out := strings.TrimRight(string(conf), "\n") + "\n"
	kind := "member"
	if m.Device {
		kind = "device"
	}
	return []byte(out + fmt.Sprintf("\n[Peer]\n# qhost %s %s\nPublicKey = %s\nAllowedIPs = %s/32\n", kind, m.Name, m.PublicKey, m.Address)), nil
}

// RemovePeer takes the section of the peer with the key out of the configuration; without it the configuration
// stays as it is.
func RemovePeer(conf []byte, key string) []byte {
	var sections [][]string
	for _, line := range strings.Split(strings.TrimRight(string(conf), "\n"), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "[") || len(sections) == 0 {
			sections = append(sections, nil)
		}
		sections[len(sections)-1] = append(sections[len(sections)-1], line)
	}
	var kept []string
	for _, s := range sections {
		if !(strings.TrimSpace(s[0]) == "[Peer]" && peerKey(s) == key) {
			kept = append(kept, s...)
		}
	}
	return []byte(strings.TrimRight(strings.Join(kept, "\n"), "\n") + "\n")
}

// HasPeer says that the key is a peer in the configuration.
func HasPeer(conf []byte, key string) bool {
	return string(RemovePeer(conf, key)) != strings.TrimRight(string(conf), "\n")+"\n"
}

func peerKey(section []string) string {
	for _, line := range section {
		if k, v, ok := strings.Cut(line, "="); ok && strings.TrimSpace(k) == "PublicKey" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
