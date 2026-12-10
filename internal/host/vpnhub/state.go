package vpnhub

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// Format is the format number of the state file.
const Format = 1

// State is /etc/qhost/vpn.json: root:qhost, 0640, readable by the administrators of the group qhost. It holds no
// private key, only public ones. It does not exist before the hub is set up or the host joins one.
type State struct {
	Format int  `json:"format"`
	Hub    *Hub `json:"hub,omitempty"`
	// Invites are the open invitations of the hub, Members the hosts that joined it and the devices it added.
	Invites []Invite `json:"invites,omitempty"`
	Members []Member `json:"members,omitempty"`
	// Membership is set when this host is a member of a hub.
	Membership *Membership `json:"membership,omitempty"`
}

// Invite is an open invitation of the hub: single use, until it expires.
type Invite struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Address string    `json:"address"`
	Expires time.Time `json:"expires"`
}

// Member is a host that joined the hub, or a device (Device) that an admin added on the hub.
type Member struct {
	Name      string    `json:"name"`
	Address   string    `json:"address"`
	PublicKey string    `json:"public_key"`
	Joined    time.Time `json:"joined"`
	Device    bool      `json:"device,omitempty"`
	// Internet says that the configuration of the device sends all its traffic through the hub, not only the network.
	Internet bool `json:"internet,omitempty"`
}

// Membership is the hub this host joined, with the public key of this host for the answer.
type Membership struct {
	Interface    string `json:"interface"`
	Invite       string `json:"invite"`
	HubDNSName   string `json:"hub_dns_name"`
	HubPort      int    `json:"hub_port"`
	HubPublicKey string `json:"hub_public_key"`
	// Address is the address of this host with the length of the network.
	Address   string `json:"address"`
	PublicKey string `json:"public_key"`
}

// Answer is the answer of this host to its invitation.
func (m Membership) Answer() Answer { return Answer{ID: m.Invite, Key: m.PublicKey} }

// TakenOver says the membership was taken over from a configuration that was there, so it has no invitation and no answer.
func (m Membership) TakenOver() bool { return m.Invite == "" }

// takenOverID stands in for the invitation of a membership that was taken over, only to check its other fields.
const takenOverID = "0000000000000000"

// Hub is the hub that this host is.
type Hub struct {
	Interface string `json:"interface"`
	DNSName   string `json:"dns_name"`
	Network   string `json:"network"`
	Address   string `json:"address"`
	Port      int    `json:"port"`
	// PublicKey is the public key of the hub, recorded with the first invitation.
	PublicKey string `json:"public_key,omitempty"`
	// PortKept says a rule opened the port before qhost took the hub over; removing the hub leaves it open. Without
	// it, qhost opened the port.
	PortKept bool `json:"port_kept,omitempty"`
}

// NewHub is the hub of the settings.
func NewHub(s Settings) Hub {
	return Hub{Interface: Interface, DNSName: s.DNSName, Network: s.Network.String(), Address: s.HubAddress().Addr().String(), Port: s.Port}
}

// Settings are the settings the hub was set up with.
func (h Hub) Settings() (Settings, error) {
	p, err := netip.ParsePrefix(h.Network)
	if err != nil {
		return Settings{}, fmt.Errorf("%s holds a network that is not valid", StatePath)
	}
	return ParseSettings(h.DNSName, p.String(), fmt.Sprint(h.Port))
}

// Marshal writes the state in its stable form.
func (s State) Marshal() ([]byte, error) {
	s.Format = Format
	b, err := json.MarshalIndent(s, "", "  ")
	return append(b, '\n'), err
}

// ParseState reads the state. Another format number, an unknown field or a hub that is not valid is refused and the
// file is never read in part. An empty file counts as no hub.
func ParseState(data []byte) (State, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return State{Format: Format}, nil
	}
	if err := formatnum.CheckJSON(StatePath, "format", data, Format); err != nil {
		return State{}, err
	}
	var s State
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return State{}, fmt.Errorf("%s cannot be read: %w", StatePath, err)
	}
	if s.Hub != nil {
		if _, err := s.Hub.Settings(); err != nil || s.Hub.Interface != Interface || (s.Hub.PublicKey != "" && CheckKey(s.Hub.PublicKey) != nil) {
			return State{}, fmt.Errorf("%s holds a hub that is not valid", StatePath)
		}
	}
	if err := s.checkMembers(); err != nil {
		return State{}, fmt.Errorf("%s holds %v", StatePath, err)
	}
	return s, nil
}

// checkMembers refuses invitations and members of a host that is no hub or outside its network, and a membership of
// a hub or one that is not valid, since their values go into the configuration of the interface.
func (s State) checkMembers() error {
	if s.Membership != nil {
		if s.Hub != nil || len(s.Invites)+len(s.Members) > 0 || s.Membership.check() != nil {
			return errors.New("a membership that is not valid")
		}
		return nil
	}
	if len(s.Invites)+len(s.Members) == 0 {
		return nil
	}
	if s.Hub == nil {
		return errors.New("members without a hub")
	}
	for _, i := range s.Invites {
		if !s.validMember(i.Name, i.Address) || !inviteIDPattern.MatchString(i.ID) {
			return errors.New("an invitation that is not valid")
		}
	}
	for _, m := range s.Members {
		if !s.validMember(m.Name, m.Address) || CheckKey(m.PublicKey) != nil || (m.Internet && !m.Device) {
			return errors.New("a member that is not valid")
		}
	}
	return nil
}

// validMember says whether name and address may be those of a member of the hub.
func (s State) validMember(name, address string) bool {
	network, _ := netip.ParsePrefix(s.Hub.Network)
	a, err := netip.ParseAddr(address)
	return CheckMemberName(name) == nil && err == nil && CheckMemberAddress(netip.PrefixFrom(a, network.Bits())) == nil && network.Contains(a)
}

// check reads the fields that came from the invitation as that invitation, so they get the same checks. A membership
// that was taken over has no invitation and is checked with a stand-in id.
func (m Membership) check() error {
	addr, err := netip.ParsePrefix(m.Address)
	id := m.Invite
	if id == "" {
		id = takenOverID
	}
	inv := Invitation{ID: id, DNSName: m.HubDNSName, Port: m.HubPort, HubKey: m.HubPublicKey, Address: addr, Expires: time.Unix(0, 0)}
	if _, perr := ParseInvitation(inv.String()); err != nil || perr != nil || m.Interface != Interface || CheckKey(m.PublicKey) != nil {
		return errors.New("not valid")
	}
	return nil
}

// Used says whether a name or an address belongs to a member or to an invitation that has not expired at now.
func (s State) Used(name string, addr netip.Addr, now time.Time) bool {
	for _, i := range s.Invites {
		if (i.Name == name || i.Address == addr.String()) && now.Before(i.Expires) {
			return true
		}
	}
	for _, m := range s.Members {
		if m.Name == name || m.Address == addr.String() {
			return true
		}
	}
	return false
}

// NextAddress is the first address of the network of the hub that no member and no open invitation has.
func (s State) NextAddress(now time.Time) (netip.Prefix, error) {
	network, err := netip.ParsePrefix(s.Hub.Network)
	if err != nil {
		return netip.Prefix{}, err
	}
	for a := network.Addr().Next().Next(); network.Contains(a); a = a.Next() {
		p := netip.PrefixFrom(a, network.Bits())
		if CheckMemberAddress(p) == nil && !s.Used("", a, now) {
			return p, nil
		}
	}
	return netip.Prefix{}, fmt.Errorf("the network %s has no free address left; remove a member or an invitation first", network)
}

// Read reads the state at path; a missing file is no hub.
func Read(path string) (State, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return State{Format: Format}, nil
	}
	if err != nil {
		return State{}, err
	}
	return ParseState(data)
}
