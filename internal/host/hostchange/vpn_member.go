package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// The member actions let own hosts join the hub, as root on each side. The hub makes a single-use invitation with an
// expiry (vpnhub.Invitation); the new host joins with it, makes its own private key, which never leaves it, and shows
// an answer with its public key; the hub takes the answer and adds the host as a peer, at once with wg set and for
// every start in its configuration. The state file holds invitations, members and the membership, never a private key,
// and the journal never holds the configuration.
const (
	// ActionVPNMemberInvite is "vpn.member-invite <name>": an invitation for a new host on the hub.
	ActionVPNMemberInvite = "vpn.member-invite"
	// ActionVPNMemberAdd is "vpn.member-add <answer>": the hub takes the answer of the new host.
	ActionVPNMemberAdd = "vpn.member-add"
	// ActionVPNMemberRemove is "vpn.member-remove <name>": the hub removes a member or an open invitation.
	ActionVPNMemberRemove = "vpn.member-remove"
	// ActionVPNJoin is "vpn.join <invitation>": this host joins the hub of the invitation.
	ActionVPNJoin = "vpn.join"
)

const (
	vpnPartPeerConfig = "vpn-peer-config"
	vpnPartPeerLive   = "vpn-peer-live"
)

// vpnPeerState is a member as a peer of the hub, added (Add) or removed by a part; the undo does the opposite.
type vpnPeerState struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Key     string `json:"key"`
	Add     bool   `json:"add"`
	// Device says that the peer is a device, which its comment in the configuration names.
	Device bool `json:"device,omitempty"`
}

func (p vpnPeerState) check() error {
	a, err := netip.ParseAddr(p.Address)
	if vpnhub.CheckMemberName(p.Name) != nil || err != nil || !a.Is4() || a.String() != p.Address || vpnhub.CheckKey(p.Key) != nil {
		return fmt.Errorf("the peer %q is not valid", p.Name)
	}
	return nil
}

func (p vpnPeerState) member() vpnhub.Member {
	return vpnhub.Member{Name: p.Name, Address: p.Address, PublicKey: p.Key, Device: p.Device}
}

// peerPart adds or removes the peer in the configuration (kind vpnPartPeerConfig) or on the running interface.
func peerPart(kind string, p vpnPeerState) Plan {
	argv := []string{"wg", "set", vpnhub.Interface, "peer", p.Key, "remove"}
	switch {
	case kind == vpnPartPeerConfig && p.Add:
		argv = []string{stepVPNMember, "peer-add", p.Name, p.Address, p.Key}
		if p.Device {
			argv = append(argv, "device")
		}
	case kind == vpnPartPeerConfig:
		argv = []string{stepVPNMember, "peer-remove", p.Key}
	case p.Add:
		argv = []string{"wg", "set", vpnhub.Interface, "peer", p.Key, "allowed-ips", p.Address + "/32"}
	}
	return Plan{
		Commands: []Command{{Argv: argv, Builtin: kind == vpnPartPeerConfig}},
		Capture:  func(context.Context) (json.RawMessage, error) { return json.Marshal(p) },
	}
}

// inversePeer does the opposite of what the recorded part did to the peer.
func inversePeer(ps recipePartState) (Plan, error) {
	var p vpnPeerState
	if err := decodeState(ps.State, &p); err != nil || p.check() != nil {
		return Plan{}, errors.New("the recorded peer is not usable")
	}
	p.Add = !p.Add
	return peerPart(ps.Kind, p), nil
}

// statePart changes the state file with the built-in step of the members and its arguments argv.
func (h VPNHost) statePart(entry string, want func(vpnhub.State) bool, argv ...string) Plan {
	return h.stateStepPart(stepVPNMember, entry, want, argv...)
}

// stateStepPart changes the state file with the built-in step and its arguments argv; the journal keeps the file
// before, which holds no private key, and want checks the file after. entry is the name of the member, the invitation or
// the hub that the step changes, see vpnStateMade.
func (h VPNHost) stateStepPart(step, entry string, want func(vpnhub.State) bool, argv ...string) Plan {
	path := h.statePath()
	var state fileState
	return Plan{
		Commands: []Command{{Argv: append([]string{step}, argv...), Builtin: true}},
		Capture: func(context.Context) (json.RawMessage, error) {
			st, err := captureFile(path)
			if err != nil {
				return nil, err
			}
			st.Entry = entry
			state = st
			return json.Marshal(st)
		},
		Seal: func(context.Context) (json.RawMessage, error) {
			after, err := resultOf(path)
			if err != nil {
				return nil, err
			}
			state.After = &after
			return json.Marshal(state)
		},
		Check: func(context.Context) error {
			if st, err := vpnhub.Read(path); err != nil || !want(st) {
				return fmt.Errorf("%s does not show the change after it", vpnhub.StatePath)
			}
			return nil
		},
	}
}

// hubState reads the state file for a plan of the hub; it must name a hub.
func (h VPNHost) hubState() (vpnhub.State, error) {
	st, err := vpnhub.Read(h.statePath())
	if err != nil {
		return st, Refusef("%v", err)
	}
	if st.Hub == nil {
		return st, Refusef("this host is not the hub of a WireGuard network; set the hub up first")
	}
	return st, nil
}

// hubRuns refuses a change of the peers while the interface of the hub is down: wg set would fail, and so its undo.
func hubRuns() error {
	if _, err := os.Stat(vpnPath("/sys/class/net/" + vpnhub.Interface)); err != nil {
		return Refusef("the hub does not run: the interface %s is missing. Start it with systemctl start %s first", vpnhub.Interface, vpnhub.Unit)
	}
	return nil
}

func (h VPNHost) planInvite(args []string, _ []byte) (Plan, error) {
	if len(args) != 1 || vpnhub.CheckMemberName(args[0]) != nil {
		return Plan{}, Argf("%s needs the name of the new host: 1 to 32 lowercase letters, digits and dashes", ActionVPNMemberInvite)
	}
	name := args[0]
	st, err := h.hubState()
	if err != nil {
		return Plan{}, err
	}
	addr, err := invitable(st, name, inviteNow())
	if err != nil {
		return Plan{}, err
	}
	guard := func(context.Context) error {
		st, err := h.hubState()
		if err == nil {
			_, err = invitable(st, name, inviteNow())
		}
		return err
	}
	part := h.statePart(name, func(st vpnhub.State) bool {
		return slices.ContainsFunc(st.Invites, func(i vpnhub.Invite) bool { return i.Name == name })
	}, "invite", name)
	sentence := fmt.Sprintf("Invite a host named %s into your WireGuard network: qhost adds a single-use invitation for the next free address "+
		"(now %s) to %s, valid for %s. It reads the private key of the hub from %s only to derive the public key and records the public key; "+
		"no private key is written. The invitation holds a random id, the address, the public key and the DNS name with the port of the hub "+
		"%s:%d. Paste it on the new host with qhost vpn join; it shows an answer that you paste here. Undo takes the invitation back.",
		name, addr.Addr(), vpnhub.StatePath, vpnhub.InviteLifetime, vpnhub.ConfigPath, st.Hub.DNSName, st.Hub.Port)
	return composePlan(sentence, guard, []recipePart{{vpnPartState, part}}), nil
}

func (h VPNHost) planMemberAdd(args []string, _ []byte) (Plan, error) {
	if len(args) != 1 {
		return Plan{}, Argf("%s needs the answer of the new host", ActionVPNMemberAdd)
	}
	ans, err := vpnhub.ParseAnswer(args[0])
	if err != nil {
		return Plan{}, Argf("%v", err)
	}
	st, err := h.hubState()
	if err != nil {
		return Plan{}, err
	}
	inv, err := acceptable(st, ans, inviteNow())
	if err != nil {
		return Plan{}, err
	}
	peer := vpnPeerState{Name: inv.Name, Address: inv.Address, Key: ans.Key, Add: true}
	guard := func(context.Context) error {
		st, err := h.hubState()
		if err != nil {
			return err
		}
		if now, err := acceptable(st, ans, inviteNow()); err != nil || now.Name != inv.Name || now.Address != inv.Address {
			return Refusef("the invitation %s is not open as it was when the plan was made; start again", ans.ID)
		}
		return hubRuns()
	}
	parts := []recipePart{
		{vpnPartPeerConfig, peerPart(vpnPartPeerConfig, peer)}, {vpnPartPeerLive, peerPart(vpnPartPeerLive, peer)},
		{vpnPartState, h.statePart(inv.Name, func(st vpnhub.State) bool {
			return slices.ContainsFunc(st.Members, func(m vpnhub.Member) bool { return m.Name == peer.Name && m.PublicKey == peer.Key })
		}, "accept", ans.ID, ans.Key)},
	}
	sentence := fmt.Sprintf("Let the host %s into your WireGuard network with the public key %s from its answer: qhost adds it as a peer with "+
		"the address %s/32 to %s (root only) for every start and with wg set to the running interface %s at once, and records it as a "+
		"member in %s. The invitation is used up with it. The other members reach it through the hub. Undo takes it out again.",
		peer.Name, peer.Key, peer.Address, vpnhub.ConfigPath, vpnhub.Interface, vpnhub.StatePath)
	return composePlan(sentence, guard, parts), nil
}

func (h VPNHost) planMemberRemove(args []string, _ []byte) (Plan, error) {
	if len(args) != 1 || vpnhub.CheckMemberName(args[0]) != nil {
		return Plan{}, Argf("%s needs the name of a member or of an open invitation", ActionVPNMemberRemove)
	}
	name := args[0]
	st, err := h.hubState()
	if err != nil {
		return Plan{}, err
	}
	// Every invitation counts at the zero time, expired or not.
	gone := func(st vpnhub.State) bool { return !st.Used(name, netip.Addr{}, time.Time{}) }
	drop := recipePart{vpnPartState, h.statePart(name, gone, "drop", name)}
	if hasInvite(st, name) {
		return composePlan(fmt.Sprintf("Take back the invitation for %s: qhost removes it from %s, so its answer is refused. Undo puts it back.",
			name, vpnhub.StatePath), nil, []recipePart{drop}), nil
	}
	i := slices.IndexFunc(st.Members, func(m vpnhub.Member) bool { return m.Name == name })
	if i < 0 {
		return Plan{}, Refusef("%s is neither a member nor an open invitation of this hub", name)
	}
	m := st.Members[i]
	peer := vpnPeerState{Name: m.Name, Address: m.Address, Key: m.PublicKey, Device: m.Device}
	guard := func(context.Context) error {
		now, err := h.hubState()
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(now.Members, func(o vpnhub.Member) bool {
			return o.Name == m.Name && o.Address == m.Address && o.PublicKey == m.PublicKey
		}) || now.InternetDevices() != st.InternetDevices() {
			return Refusef("the member %s changed since the plan was made; start again", name)
		}
		return hubRuns()
	}
	parts := []recipePart{{vpnPartPeerLive, peerPart(vpnPartPeerLive, peer)}, {vpnPartPeerConfig, peerPart(vpnPartPeerConfig, peer)}, drop}
	what := "host"
	if m.Device {
		what = "device"
	}
	sentence := fmt.Sprintf("Remove the %s %s (address %s, public key %s) from your WireGuard network: qhost takes the peer off the running "+
		"interface %s with wg set, out of %s and out of %s. The %s can no longer reach the hub or the other members; its own configuration "+
		"stays there until it is removed on that %s. If SSH on the %s is open only through the VPN, it loses its access. Undo adds it again with the same key.",
		what, name, m.Address, m.PublicKey, vpnhub.Interface, vpnhub.ConfigPath, vpnhub.StatePath, what, what, what)
	if m.Internet && st.InternetDevices() == 1 {
		network, _ := netip.ParsePrefix(st.Hub.Network)
		parts = append(parts, h.egressParts(network.Masked(), false)...)
		sentence += h.egressSentence(network.Masked(), false)
	}
	return composePlan(sentence, guard, parts), nil
}

func hasInvite(st vpnhub.State, name string) bool {
	return slices.ContainsFunc(st.Invites, func(i vpnhub.Invite) bool { return i.Name == name })
}

func (h VPNHost) planJoin(args []string, _ []byte) (Plan, error) {
	if len(args) != 1 {
		return Plan{}, Argf("%s needs the invitation from the hub", ActionVPNJoin)
	}
	inv, err := vpnhub.ParseInvitation(args[0])
	if err != nil {
		return Plan{}, Argf("%v", err)
	}
	expired := func(context.Context) error {
		if !inviteNow().Before(inv.Expires) {
			return Refusef("the invitation expired at %s UTC; ask for a new one on the hub", inv.Expires.UTC().Format(time.DateTime))
		}
		return nil
	}
	if err := expired(context.Background()); err != nil {
		return Plan{}, err
	}
	svc, err := h.serviceUpPart()
	if err != nil {
		return Plan{}, err
	}
	text := inv.String()
	parts := []recipePart{
		{vpnPartConfig, h.configPart([]string{stepVPNMember, "join-config", text}, inv.Address.Masked())},
		{vpnPartService, svc},
		{vpnPartState, h.statePart(inv.ID, func(st vpnhub.State) bool { return st.Membership != nil && st.Membership.Invite == inv.ID }, "join-state", text)},
	}
	sentence := fmt.Sprintf("Join the WireGuard network of the hub %s with this invitation: qhost makes the private key of this host here with "+
		"wg genkey and keeps it only in %s (root only); it never leaves this host and is never shown, journaled or logged. The configuration "+
		"gives this host the address %s and the hub as its only peer at %s with the public key %s, through which it reaches the network %s. "+
		"qhost starts %s now and at every boot and records the membership with the public key of this host in %s. Then it shows the answer "+
		"to paste on the hub; until then the hub does not let this host in. Undo takes all of it back.",
		inv.DNSName, vpnhub.ConfigPath, inv.Address, inv.Endpoint(), inv.HubKey, inv.Address.Masked(), vpnhub.Unit, vpnhub.StatePath)
	return composePlan(sentence, expired, parts), nil
}
