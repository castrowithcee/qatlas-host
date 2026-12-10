package hostchange

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// stepVPNDevice is the built-in step of the devices of the WireGuard network, run as root by qhost itself. It is a
// built-in step with output: add writes the configuration of the device, only once it succeeded, and the runner hands
// it on only to the output of a plan that asks for it (Plan.Live). Every argument is checked again here; a private key
// is never one of them.
//
//	add <name> <address> vpn [<key>]             on the hub: records the device with the key, or without one makes its
//	add <name> <address> internet <dns> [<key>]  key pair with wg genkey, and writes the configuration of the device
//	peer <name>                                  on the hub: adds the device that the state names as a peer to the
//	                                             configuration of the interface
//	nat <on|off> <network>                       on the hub: adds or takes out the PostUp and PreDown lines of the NAT
//	                                             of the network in the configuration of the interface
const stepVPNDevice = "vpn-device"

func runVPNDeviceStep(c Command) ([]byte, error) {
	bad := fmt.Errorf("built-in step %s has the wrong arguments", stepVPNDevice)
	a := c.Argv[1:]
	switch {
	case len(a) >= 4 && len(a) <= 6 && a[0] == "add":
		d, err := parseDeviceArgs(append([]string{a[1]}, a[3:]...))
		addr, aerr := netip.ParseAddr(a[2])
		if err != nil || aerr != nil || !addr.Is4() || addr.String() != a[2] {
			return nil, bad
		}
		return addDevice(d, addr)
	case len(a) == 2 && a[0] == "peer" && vpnhub.CheckMemberName(a[1]) == nil:
		return nil, addDevicePeer(a[1])
	case len(a) == 3 && a[0] == "nat":
		return nil, setNATStep(a[1], a[2], bad)
	}
	return nil, bad
}

// setNATStep adds (on) or takes out (off) the NAT lines of the network in the configuration of the hub.
func setNATStep(verb, network string, bad error) error {
	n, err := vpnhub.CheckNetwork(network)
	if err != nil || n.String() != network || (verb != "on" && verb != "off") {
		return bad
	}
	return changeVPNConfig(func(conf []byte) ([]byte, error) { return vpnhub.SetNAT(conf, n, verb == "on"), nil })
}

// addDevice records the device and returns its configuration. The private key it makes lives in this process and the
// returned configuration only; an error never carries it.
func addDevice(d deviceArgs, addr netip.Addr) ([]byte, error) {
	hubKey, err := vpnOwnPublicKey()
	if err != nil {
		return nil, err
	}
	key, private := d.key, ""
	if key == "" {
		if private, err = wgGenKey(); err != nil {
			return nil, fmt.Errorf("make the key pair of the device with wg genkey: %w", err)
		}
		if key, err = vpnhub.PublicKey(private); err != nil {
			return nil, errors.New("wg genkey did not return a private key")
		}
	}
	now := inviteNow()
	var conf []byte
	err = changeVPNState(func(st *vpnhub.State) error {
		if st.Hub == nil {
			return errors.New("this host is not the hub of a WireGuard network")
		}
		st.Hub.PublicKey = hubKey
		next, err := deviceAddable(*st, d.name, key, now)
		if err != nil {
			return err
		}
		if next.Addr() != addr {
			return Refusef("the next free address is %s now, not %s; start again", next.Addr(), addr)
		}
		m := vpnhub.Member{Name: d.name, Address: addr.String(), PublicKey: key, Joined: now.UTC().Truncate(time.Second), Device: true,
			Internet: d.internet()}
		st.Members = append(st.Members, m)
		conf, err = vpnhub.DeviceConfig(*st.Hub, m, private, d.dns)
		return err
	})
	if err != nil {
		return nil, err
	}
	return conf, nil
}

func addDevicePeer(name string) error {
	st, err := vpnhub.Read(vpnPath(vpnhub.StatePath))
	if err != nil {
		return err
	}
	i := slices.IndexFunc(st.Members, func(m vpnhub.Member) bool { return m.Name == name && m.Device })
	if i < 0 {
		return fmt.Errorf("%s names no device %s", vpnhub.StatePath, name)
	}
	return changeVPNConfig(func(conf []byte) ([]byte, error) { return vpnhub.AddPeer(conf, st.Members[i]) })
}
