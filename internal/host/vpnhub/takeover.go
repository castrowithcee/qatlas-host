package vpnhub

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"
)

// Takeover is a configuration that fits the model of qhost, as a hub or as a member, with what qhost records of it.
type Takeover struct {
	Role    Role
	Network netip.Prefix
	// Address is the address of this host with the length of the network.
	Address   netip.Prefix
	PublicKey string
	// Port is the port a hub listens on.
	Port int
	// Members are the peers of a hub, each named after its address.
	Members []Member
	// HubDNSName, HubPort and HubKey are the one peer of a member.
	HubDNSName string
	HubPort    int
	HubKey     string
}

// CheckTakeover says whether the configuration fits the model of qhost: a hub on the first address of a private IPv4
// network with peers of single addresses in it, or a member whose one peer is the hub at a DNS name for the whole
// network. The error is the reason, in words for the admin.
func CheckTakeover(c WGConfig) (Takeover, error) {
	switch {
	case c.PublicKey == "":
		return Takeover{}, errors.New("it has no private key")
	case len(c.Foreign) > 0:
		return Takeover{}, fmt.Errorf("it uses %s, which qhost does not lead; remove it to take the interface over", strings.Join(c.Foreign, ", "))
	case len(c.Addresses) != 1:
		return Takeover{}, fmt.Errorf("it has %d addresses; qhost leads one IPv4 address per interface", len(c.Addresses))
	case !c.Addresses[0].Addr().Is4():
		return Takeover{}, fmt.Errorf("its address %s is no IPv4 address", c.Addresses[0])
	}
	network, err := CheckNetwork(c.Addresses[0].Masked().String())
	if err != nil {
		return Takeover{}, err
	}
	t := Takeover{Role: c.Role(), Network: network, Address: c.Addresses[0], PublicKey: c.PublicKey, Port: c.ListenPort}
	switch {
	case t.Role == RoleHub:
		return t, t.hubPeers(c.Peers)
	case t.Role == RoleMember:
		return t, t.hubPeer(c.Peers[0])
	case c.ListenPort == 0 && c.withEndpoint() == 0:
		return Takeover{}, errors.New("it has no ListenPort and no peer with an endpoint, so it is neither a hub nor a member")
	}
	return Takeover{}, errors.New("peers have an endpoint: a hub of qhost has none, and a member has the hub as its only peer")
}

func (t *Takeover) hubPeers(peers []WGPeer) error {
	if t.Address.Addr() != t.Network.Addr().Next() {
		return fmt.Errorf("a hub of qhost has the first address of its network, %s, not %s", t.Network.Addr().Next(), t.Address.Addr())
	}
	for _, p := range peers {
		if len(p.AllowedIPs) != 1 || p.AllowedIPs[0].Bits() != 32 || !t.Network.Contains(p.AllowedIPs[0].Addr()) ||
			CheckMemberAddress(netip.PrefixFrom(p.AllowedIPs[0].Addr(), t.Network.Bits())) != nil {
			return fmt.Errorf("the peer %s does not have exactly one address of the network %s with /32", p.PublicKey, t.Network)
		}
		a := p.AllowedIPs[0].Addr()
		if (State{Members: t.Members}).Used("", a, time.Time{}) {
			return fmt.Errorf("two peers have the address %s", a)
		}
		t.Members = append(t.Members, Member{Name: "peer-" + strings.ReplaceAll(a.String(), ".", "-"), Address: a.String(), PublicKey: p.PublicKey})
	}
	return nil
}

func (t *Takeover) hubPeer(p WGPeer) error {
	host, port, _ := cutLast(p.Endpoint, ":")
	name, err := CheckDNSName(host)
	if err != nil {
		return fmt.Errorf("the endpoint of the hub is not a DNS name with its port: %v", err)
	}
	if len(p.AllowedIPs) != 1 || p.AllowedIPs[0] != t.Network {
		return fmt.Errorf("its peer does not allow exactly the network %s, so it is not the hub of that network", t.Network)
	}
	if err := CheckMemberAddress(t.Address); err != nil {
		return err
	}
	t.HubDNSName, t.HubKey = name, p.PublicKey
	t.HubPort, err = portOf(port)
	return err
}

// HubState is the state of the hub after the takeover, reachable as dnsName; the peers become members that joined now.
// portKept says a rule opened the port before.
func (t Takeover) HubState(dnsName string, portKept bool, now time.Time) State {
	hub := Hub{Interface: Interface, DNSName: dnsName, Network: t.Network.String(), Address: t.Address.Addr().String(), Port: t.Port,
		PublicKey: t.PublicKey, PortKept: portKept}
	st := State{Format: Format, Hub: &hub}
	for _, m := range t.Members {
		m.Joined = now.UTC().Truncate(time.Second)
		st.Members = append(st.Members, m)
	}
	return st
}

// MemberState is the state of the member after the takeover. It has no invitation, so it has no answer either.
func (t Takeover) MemberState() State {
	return State{Format: Format, Membership: &Membership{Interface: Interface, HubDNSName: t.HubDNSName, HubPort: t.HubPort,
		HubPublicKey: t.HubKey, Address: t.Address.String(), PublicKey: t.PublicKey}}
}

// PeerKeys are the public keys of the peers that the configuration holds.
func (t Takeover) PeerKeys() []string {
	if t.Role == RoleMember {
		return []string{t.HubKey}
	}
	var keys []string
	for _, m := range t.Members {
		keys = append(keys, m.PublicKey)
	}
	return keys
}

// CheckLivePeers refuses a takeover while the running interface has peers that its configuration does not hold: they
// were set with wg set and not saved, and the interface of qhost, started from the file, would lose them.
func (t Takeover) CheckLivePeers(iface string, live []string) error {
	n := 0
	for _, k := range live {
		if !slices.Contains(t.PeerKeys(), k) {
			n++
		}
	}
	if n > 0 {
		return fmt.Errorf("the running interface has %d peers that its configuration does not hold; save them first, "+
			"with wg-quick save %s or by adding them to the file", n, iface)
	}
	return nil
}

// LivePeerKeys reads the public keys of the peers from the output of "wg show <interface> dump". The first line is the
// interface with its private key and is skipped; a line of a peer has eight fields, the second its preshared key,
// which is not read.
func LivePeerKeys(dump []byte) []string {
	var keys []string
	for _, line := range strings.Split(string(dump), "\n") {
		if f := strings.Split(line, "\t"); len(f) == 8 && CheckKey(f[0]) == nil {
			keys = append(keys, f[0])
		}
	}
	return keys
}
