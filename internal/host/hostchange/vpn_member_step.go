package hostchange

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// stepVPNMember is the built-in step of the members of the WireGuard network, run as root by qhost itself. Every
// argument is checked again here; a private key is never one of them.
//
//	invite <name>                    on the hub: adds a single-use invitation with the next free address and records
//	                                 the public key of the hub, which it derives from the configuration
//	accept <id> <key>                on the hub: turns the open invitation into a member with the key
//	drop <name>                      on the hub: removes the invitation or the member
//	peer-add <name> <address> <key> [device]  on the hub: adds the member as a peer to the configuration of the interface
//	peer-remove <key>                on the hub: takes the peer out of it; a peer that is not there counts as removed
//	join-config <invitation>         on a new host: makes its private key with "wg genkey" and creates the
//	                                 configuration with the hub as its peer, root only (0600), never over a file
//	join-state <invitation>          on a new host: records the membership with the public key of this host
const stepVPNMember = "vpn-member"

// errStepArgs marks arguments a step of the members refuses.
var errStepArgs = errors.New("wrong arguments")

var vpnMemberSteps = map[string]func(a []string) error{
	"invite": func(a []string) error {
		if len(a) != 1 || vpnhub.CheckMemberName(a[0]) != nil {
			return errStepArgs
		}
		return runVPNInvite(a[0])
	},
	"accept": func(a []string) error {
		if len(a) != 2 {
			return errStepArgs
		}
		ans, err := vpnhub.ParseAnswer(vpnhub.Answer{ID: a[0], Key: a[1]}.String())
		if err != nil {
			return errStepArgs
		}
		return changeVPNState(func(st *vpnhub.State) error { return acceptMember(st, ans, inviteNow()) })
	},
	"drop": func(a []string) error {
		if len(a) != 1 || vpnhub.CheckMemberName(a[0]) != nil {
			return errStepArgs
		}
		return changeVPNState(func(st *vpnhub.State) error { return dropMember(st, a[0]) })
	},
	"peer-add": func(a []string) error {
		device := len(a) == 4 && a[3] == "device"
		if len(a) != 3 && !device {
			return errStepArgs
		}
		p := vpnPeerState{Name: a[0], Address: a[1], Key: a[2], Device: device}
		if p.check() != nil {
			return errStepArgs
		}
		return changeVPNConfig(func(conf []byte) ([]byte, error) { return vpnhub.AddPeer(conf, p.member()) })
	},
	"peer-remove": func(a []string) error {
		if len(a) != 1 || vpnhub.CheckKey(a[0]) != nil {
			return errStepArgs
		}
		return changeVPNConfig(func(conf []byte) ([]byte, error) { return vpnhub.RemovePeer(conf, a[0]), nil })
	},
	"join-config": func(a []string) error {
		inv, err := stepInvitation(a)
		if err != nil {
			return err
		}
		return createVPNConfig(func(key string) []byte { return vpnhub.MemberConfig(inv, key) })
	},
	"join-state": func(a []string) error {
		inv, err := stepInvitation(a)
		if err != nil {
			return err
		}
		return recordMembership(inv)
	},
}

func stepInvitation(a []string) (vpnhub.Invitation, error) {
	if len(a) != 1 {
		return vpnhub.Invitation{}, errStepArgs
	}
	inv, err := vpnhub.ParseInvitation(a[0])
	if err != nil {
		return vpnhub.Invitation{}, errStepArgs
	}
	return inv, nil
}

func runVPNMemberStep(c Command) error {
	err := errStepArgs
	if len(c.Argv) >= 2 && vpnMemberSteps[c.Argv[1]] != nil {
		err = vpnMemberSteps[c.Argv[1]](c.Argv[2:])
	}
	if errors.Is(err, errStepArgs) {
		return fmt.Errorf("built-in step %s has the wrong arguments", stepVPNMember)
	}
	return err
}

func runVPNInvite(name string) error {
	hubKey, err := vpnOwnPublicKey()
	if err != nil {
		return err
	}
	var id [8]byte
	if _, err := rand.Read(id[:]); err != nil {
		return err
	}
	now := inviteNow()
	return changeVPNState(func(st *vpnhub.State) error {
		addr, err := invitable(*st, name, now)
		if err != nil {
			return err
		}
		st.Invites = slices.DeleteFunc(st.Invites, func(i vpnhub.Invite) bool { return !now.Before(i.Expires) })
		st.Hub.PublicKey = hubKey
		st.Invites = append(st.Invites, vpnhub.Invite{ID: hex.EncodeToString(id[:]), Name: name, Address: addr.Addr().String(),
			Expires: now.Add(vpnhub.InviteLifetime).UTC().Truncate(time.Second)})
		return nil
	})
}

// invitable returns the address for a new invitation, or refuses: this host is not the hub, the name is taken or the
// network is full.
func invitable(st vpnhub.State, name string, now time.Time) (netip.Prefix, error) {
	if st.Hub == nil {
		return netip.Prefix{}, Refusef("this host is not the hub of a WireGuard network; set the hub up first")
	}
	if st.Used(name, netip.Addr{}, now) {
		return netip.Prefix{}, Refusef("the name %s belongs to a member or an open invitation already; choose another name or remove it first", name)
	}
	addr, err := st.NextAddress(now)
	if err != nil {
		return netip.Prefix{}, Refusef("%v", err)
	}
	return addr, nil
}

// acceptable returns the open invitation that the answer answers, or refuses an invitation that was used, removed,
// never made here or that expired, and a key that the hub or a member has already.
func acceptable(st vpnhub.State, a vpnhub.Answer, now time.Time) (vpnhub.Invite, error) {
	if st.Hub == nil {
		return vpnhub.Invite{}, Refusef("this host is not the hub of a WireGuard network")
	}
	i := slices.IndexFunc(st.Invites, func(i vpnhub.Invite) bool { return i.ID == a.ID })
	if i < 0 {
		return vpnhub.Invite{}, Refusef("no open invitation of this hub has the id %s: it was used already, removed or made by another hub", a.ID)
	}
	inv := st.Invites[i]
	if !now.Before(inv.Expires) {
		return vpnhub.Invite{}, Refusef("the invitation for %s expired at %s UTC; remove it and make a new one", inv.Name, inv.Expires.UTC().Format(time.DateTime))
	}
	if a.Key == st.Hub.PublicKey || slices.ContainsFunc(st.Members, func(m vpnhub.Member) bool { return m.PublicKey == a.Key }) {
		return vpnhub.Invite{}, Refusef("the key of the answer belongs to the hub or to a member already; the new host must make its own key")
	}
	return inv, nil
}

func acceptMember(st *vpnhub.State, a vpnhub.Answer, now time.Time) error {
	inv, err := acceptable(*st, a, now)
	if err != nil {
		return err
	}
	st.Invites = slices.DeleteFunc(st.Invites, func(i vpnhub.Invite) bool { return i.ID == a.ID })
	st.Members = append(st.Members, vpnhub.Member{Name: inv.Name, Address: inv.Address, PublicKey: a.Key, Joined: now.UTC().Truncate(time.Second)})
	return nil
}

func dropMember(st *vpnhub.State, name string) error {
	n := len(st.Invites) + len(st.Members)
	st.Invites = slices.DeleteFunc(st.Invites, func(i vpnhub.Invite) bool { return i.Name == name })
	st.Members = slices.DeleteFunc(st.Members, func(m vpnhub.Member) bool { return m.Name == name })
	if len(st.Invites)+len(st.Members) == n {
		return fmt.Errorf("%s is neither a member nor an open invitation", name)
	}
	return nil
}

func recordMembership(inv vpnhub.Invitation) error {
	key, err := vpnOwnPublicKey()
	if err != nil {
		return err
	}
	return changeVPNState(func(st *vpnhub.State) error {
		if st.Hub != nil || st.Membership != nil {
			return errors.New("this host is a hub or a member already")
		}
		st.Membership = &vpnhub.Membership{Interface: vpnhub.Interface, Invite: inv.ID, HubDNSName: inv.DNSName, HubPort: inv.Port,
			HubPublicKey: inv.HubKey, Address: inv.Address.String(), PublicKey: key}
		return nil
	})
}

// changeVPNState rewrites the state file in place with what change makes of it; a missing file is an empty state.
func changeVPNState(change func(*vpnhub.State) error) error {
	path := vpnPath(vpnhub.StatePath)
	cur, err := captureFile(path)
	if err != nil {
		return err
	}
	st, err := vpnhub.ParseState(cur.Content)
	if err != nil {
		return err
	}
	if err := change(&st); err != nil {
		return err
	}
	data, err := st.Marshal()
	if err != nil {
		return err
	}
	return writeFile(path, data, systemFileOps)
}

// changeVPNConfig rewrites the configuration of the interface in place, so it keeps root only (0600). Its content
// holds the private key and stays in this process.
func changeVPNConfig(change func([]byte) ([]byte, error)) error {
	path := vpnPath(vpnhub.ConfigPath)
	cur, err := captureFile(path)
	if err != nil {
		return err
	}
	if !cur.Existed {
		return fmt.Errorf("%s is missing", vpnhub.ConfigPath)
	}
	data, err := change(cur.Content)
	if err != nil {
		return err
	}
	return writeFile(path, data, systemFileOps)
}

// vpnOwnPublicKey derives the public key of this host from the private key in its configuration.
func vpnOwnPublicKey() (string, error) {
	cur, err := captureFile(vpnPath(vpnhub.ConfigPath))
	if err != nil || !cur.Existed {
		return "", fmt.Errorf("%s cannot be read", vpnhub.ConfigPath)
	}
	private, err := vpnhub.PrivateKeyOf(cur.Content)
	if err != nil {
		return "", err
	}
	key, err := vpnhub.PublicKey(private)
	if err != nil {
		return "", fmt.Errorf("%s holds no valid private key", vpnhub.ConfigPath)
	}
	return key, nil
}
