package hostchange

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// stepVPNTakeOver is the built-in step of the takeover of a WireGuard that is there already, run as root by qhost
// itself. Every argument is checked again here; a private key is never one of them.
//
//	move <from> <to>                        moves /etc/wireguard/<from>.conf to <to>.conf, never over a file
//	hub-state <dns-name> <network> <port> <opens-port|keeps-port>
//	                                        reads qhost0.conf as a hub with this network and port and records the hub
//	                                        with its peers as members, its public key and whether a rule opened the port
//	                                        before (keeps-port)
//	member-state                            reads qhost0.conf as a member and records the membership
const stepVPNTakeOver = "vpn-take-over"

func runVPNTakeOverStep(c Command) error {
	a := c.Argv[1:]
	switch {
	case len(a) == 3 && a[0] == "move" && vpnhub.CheckInterfaceName(a[1]) == nil && vpnhub.CheckInterfaceName(a[2]) == nil:
		return moveVPNConfig(a[1], a[2])
	case len(a) == 5 && a[0] == "hub-state" && (a[4] == hubOpensPort || a[4] == hubKeepsPort):
		s, err := vpnhub.ParseSettings(a[1], a[2], a[3])
		if err == nil {
			return recordTakeOver(&s, a[4] == hubKeepsPort)
		}
	case len(a) == 1 && a[0] == "member-state":
		return recordTakeOver(nil, false)
	}
	return fmt.Errorf("built-in step %s has the wrong arguments", stepVPNTakeOver)
}

// moveVPNConfig renames the configuration within its folder, so it keeps its inode, owner and mode.
func moveVPNConfig(from, to string) error {
	src := vpnPath(vpnhub.ConfigPathOf(from))
	dir, name, err := openParentDir(src)
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	var st unix.Stat_t
	if err := unix.Fstatat(dir, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil || st.Mode&unix.S_IFMT != unix.S_IFREG {
		return fmt.Errorf("%s is missing or not a regular file", vpnhub.ConfigPathOf(from))
	}
	if err := unix.Renameat2(dir, name, dir, to+".conf", unix.RENAME_NOREPLACE); err != nil {
		return fmt.Errorf("move %s to %s (an existing file is never overwritten): %w", vpnhub.ConfigPathOf(from), vpnhub.ConfigPathOf(to), err)
	}
	return nil
}

// recordTakeOver reads the moved configuration and records it as the hub of the settings, or as a membership when
// hub is nil. Its content, with the private key, stays in this process.
func recordTakeOver(hub *vpnhub.Settings, portKept bool) error {
	cur, err := captureFile(vpnPath(vpnhub.ConfigPath))
	if err != nil || !cur.Existed {
		return fmt.Errorf("%s cannot be read", vpnhub.ConfigPath)
	}
	t, err := takeOverOf(cur.Content)
	if err != nil {
		return fmt.Errorf("%s does not fit the model of qhost: %w", vpnhub.ConfigPath, err)
	}
	return changeVPNState(func(st *vpnhub.State) error {
		switch {
		case st.Hub != nil || st.Membership != nil:
			return errors.New("this host is a hub or a member already")
		case hub == nil && t.Role == vpnhub.RoleMember:
			*st = t.MemberState()
		case hub != nil && t.Role == vpnhub.RoleHub && t.Network == hub.Network && t.Port == hub.Port:
			*st = t.HubState(hub.DNSName, portKept, inviteNow())
		default:
			return fmt.Errorf("%s is not what the takeover was planned for", vpnhub.ConfigPath)
		}
		return nil
	})
}
