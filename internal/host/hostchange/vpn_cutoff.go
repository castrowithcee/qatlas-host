package hostchange

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net/netip"
	"os"
	"os/exec"
	"reflect"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// vpnConfigHead starts every configuration of the interface that qhost makes.
const vpnConfigHead = "# Written by qhost for "

// cutOffVPN completes the states of the parts of a VPN action that did not finish and drops the parts that do not stand
// and whose undo would fail then or undo what somebody else did.
func (h VPNHost) cutOffVPN(ctx context.Context, js *recipeJournalState) error {
	parts := []recipePartState{}
	for _, p := range js.Parts {
		if complete := h.cutOffPart(p.Kind); complete != nil && len(p.State) > 0 && (p.Kind == vpnPartConfig || string(p.State) != noFileState) {
			var err error
			if p.State, err = complete(ctx, p.State); err != nil {
				return err
			}
			if p.State == nil {
				continue
			}
		}
		parts = append(parts, p)
	}
	js.Parts = parts
	return nil
}

func (h VPNHost) cutOffPart(kind string) completeState {
	switch kind {
	case vpnPartConfig:
		return keepIf(func(context.Context, *struct{}) (bool, error) {
			conf, err := captureFileOrMissingFolder(vpnPath(vpnhub.ConfigPath))
			defer clear(conf.Content)
			return !conf.Existed || bytes.HasPrefix(conf.Content, []byte(vpnConfigHead)), err
		})
	case vpnPartSysctl:
		return cutOff(func(_ context.Context, st *fileState) error { return st.settle(nil) })
	case vpnPartState:
		return cutOff(func(_ context.Context, st *fileState) error { return st.settle(st.vpnStateMade) })
	case vpnPartPort:
		return cutOff(h.Firewall.cutOffPort(true))
	case vpnPartRoute, vpnPartInternetRoute:
		return keepIf(func(_ context.Context, st *vpnRouteState) (bool, error) {
			n, err := vpnhub.CheckNetwork(st.Network)
			if err != nil || st.Firewall == fwFirewalld { // its undo passes over what is there or gone
				return true, nil
			}
			there, err := hasUFWRoute(h.Firewall.Env.FS, n, kind == vpnPartInternetRoute)
			return err != nil || there == st.Add, nil
		})
	case vpnPartNATLive:
		return keepIf(func(ctx context.Context, st *vpnNATState) (bool, error) {
			n, err := vpnhub.CheckNetwork(st.Network)
			if err != nil {
				return true, nil
			}
			there, err := h.HasNAT(ctx, n)
			return there == st.On, err
		})
	}
	return h.cutOffPeerPart(kind)
}

func (h VPNHost) cutOffPeerPart(kind string) completeState {
	switch kind {
	case vpnPartPeerConfig:
		return keepIf(func(_ context.Context, st *vpnPeerState) (bool, error) {
			conf, err := captureFile(vpnPath(vpnhub.ConfigPath))
			defer clear(conf.Content)
			return st.Add || !vpnhub.HasPeer(conf.Content, st.Key), err
		})
	case vpnPartDevicePeer:
		return keepIf(func(_ context.Context, st *vpnPeerState) (there bool, err error) {
			*st, there, err = h.devicePeer(st.Name)
			return there, err
		})
	case vpnPartMove:
		return keepIf(func(_ context.Context, st *vpnMoveState) (bool, error) {
			if vpnhub.CheckInterfaceName(st.From) != nil {
				return true, nil
			}
			_, err := os.Lstat(vpnPath(vpnhub.ConfigPathOf(st.From)))
			return errors.Is(err, fs.ErrNotExist), nil
		})
	}
	return nil
}

// keepIf completes a part with keep, which says whether its undo still has something to do.
func keepIf[T any](keep func(ctx context.Context, st *T) (bool, error)) completeState {
	return cutOff(func(ctx context.Context, st *T) error {
		if ok, err := keep(ctx, st); err != nil || ok {
			return err
		}
		return errNothingStands
	})
}

// devicePeer is the device with the name in the state file as the peer that a part added. The undo takes the peer away
// before it puts the state file back, so a device that is not there has no peer either.
func (h VPNHost) devicePeer(name string) (vpnPeerState, bool, error) {
	st, err := vpnhub.Read(h.statePath())
	i := slices.IndexFunc(st.Members, func(m vpnhub.Member) bool { return m.Name == name && m.Device })
	if err != nil || i < 0 {
		return vpnPeerState{}, false, err
	}
	m := st.Members[i]
	return vpnPeerState{Name: m.Name, Address: m.Address, Key: m.PublicKey, Add: true}, true, nil
}

// vpnStateMade says that now differs from the state file before in what the change does only: the entry it names, with
// which come the public key of the hub and the end of expired invitations, or on a host without a VPN the whole state.
func (st *fileState) vpnStateMade(now []byte) bool {
	if st.halfBack(now) {
		return true
	}
	was, wasErr := vpnhub.ParseState(st.Content)
	is, isErr := vpnhub.ParseState(now)
	if wasErr != nil || isErr != nil {
		return false
	}
	if was.Hub == nil && was.Membership == nil {
		return st.vpnBegun(is)
	}
	if was.Hub == nil || is.Hub == nil {
		return false
	}
	was.Invites = slices.DeleteFunc(was.Invites, func(i vpnhub.Invite) bool {
		return !slices.Contains(is.Invites, i) && !inviteNow().Before(i.Expires)
	})
	for _, s := range []*vpnhub.State{&was, &is} {
		s.Hub.PublicKey = ""
		s.Invites = slices.DeleteFunc(s.Invites, func(i vpnhub.Invite) bool { return i.Name == st.Entry })
		s.Members = slices.DeleteFunc(s.Members, func(m vpnhub.Member) bool { return m.Name == st.Entry })
	}
	same := func(a, b vpnhub.Member) bool { return reflect.DeepEqual(a, b) }
	return *was.Hub == *is.Hub && slices.Equal(was.Invites, is.Invites) && slices.EqualFunc(was.Members, is.Members, same)
}

// vpnBegun says that is, on a host that had no VPN, is the hub or the membership that the change makes.
func (st *fileState) vpnBegun(is vpnhub.State) bool {
	return is.Membership != nil && is.Membership.Invite == st.Entry || is.Hub != nil && is.Hub.DNSName == st.Entry && len(is.Invites) == 0
}

// halfBack says of a JSON file that its restore wrote all of the previous content and did not cut off the rest: nothing
// but that leaves a whole document with something after it.
func (st *fileState) halfBack(now []byte) bool {
	return len(st.Content) > 0 && bytes.HasPrefix(now, st.Content)
}

// hasNAT asks iptables for the NAT rule of the network on the running interface.
func hasNAT(ctx context.Context, n netip.Prefix) (bool, error) {
	argv := vpnhub.NATArgv(n, "-C")
	err := exec.CommandContext(ctx, argv[0], argv[1:]...).Run()
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}
