package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// The device action adds a device of the admin, such as a phone or a laptop, to the network of the hub as a member
// marked as a device. Without a public key, the built-in step makes the key pair as root and writes the configuration
// of the device with its private key to the output of the change; that output is the only place the private key ever
// goes, never an argument, the journal, the state file, the configuration of the hub or an error. With the public key
// that the app of the device made, only that key is added. A device with internet sends all its traffic through the hub
// and gets the DNS server the admin names; the first such device turns on the forwarding to the outside with NAT
// (vpn_egress.go). vpn.member-remove removes a device like a member.
const (
	// ActionVPNDeviceAdd is "vpn.device-add <name> vpn [<public key>]" or "vpn.device-add <name> internet <dns> [<public key>]".
	ActionVPNDeviceAdd = "vpn.device-add"
	// DeviceReachVPN sends only the traffic of the network through the hub, DeviceReachInternet all of it.
	DeviceReachVPN      = "vpn"
	DeviceReachInternet = "internet"

	vpnPartDevicePeer = "vpn-device-peer"
)

type deviceArgs struct {
	name, reach, dns, key string
}

func (d deviceArgs) internet() bool { return d.reach == DeviceReachInternet }

// args are the arguments of the step and the action after the name and the address.
func (d deviceArgs) args() []string {
	out := []string{d.reach}
	if d.internet() {
		out = append(out, d.dns)
	}
	if d.key != "" {
		out = append(out, d.key)
	}
	return out
}

// parseDeviceArgs checks the name, the reach, the DNS server and the pasted public key before any of them reaches a
// configuration.
func parseDeviceArgs(args []string) (deviceArgs, error) {
	usage := Argf("%s needs the name of the device (1 to 32 lowercase letters, digits and dashes), then %s, or %s with the IP "+
		"address of a DNS server, and only for a key that the app of the device made, its public key", ActionVPNDeviceAdd, DeviceReachVPN, DeviceReachInternet)
	if len(args) < 2 || vpnhub.CheckMemberName(args[0]) != nil || (args[1] != DeviceReachVPN && args[1] != DeviceReachInternet) {
		return deviceArgs{}, usage
	}
	d, rest := deviceArgs{name: args[0], reach: args[1]}, args[2:]
	if d.internet() {
		if len(rest) == 0 {
			return deviceArgs{}, usage
		}
		if _, err := vpnhub.CheckDNSServer(rest[0]); err != nil {
			return deviceArgs{}, Argf("%v", err)
		}
		d.dns, rest = rest[0], rest[1:]
	}
	if len(rest) > 1 {
		return deviceArgs{}, usage
	}
	if len(rest) == 1 {
		if vpnhub.CheckKey(rest[0]) != nil {
			return deviceArgs{}, Argf("this is not a public WireGuard key: copy the public key from the app of the device, " +
				"44 characters of base64 that end in =")
		}
		d.key = rest[0]
	}
	return d, nil
}

// deviceAddable returns the address for a new device, or refuses: this host is not the hub, the name is taken, the
// network is full or the key belongs to the hub or a member already.
func deviceAddable(st vpnhub.State, name, key string, now time.Time) (netip.Prefix, error) {
	addr, err := invitable(st, name, now)
	if err == nil && key != "" && (key == st.Hub.PublicKey || slices.ContainsFunc(st.Members, func(m vpnhub.Member) bool { return m.PublicKey == key })) {
		return netip.Prefix{}, Refusef("the key belongs to the hub or to a member already; every device needs its own key")
	}
	return addr, err
}

func (h VPNHost) planDeviceAdd(args []string, _ []byte) (Plan, error) {
	d, err := parseDeviceArgs(args)
	if err != nil {
		return Plan{}, err
	}
	st, err := h.hubState()
	if err != nil {
		return Plan{}, err
	}
	next := func(st vpnhub.State) (netip.Prefix, error) { return deviceAddable(st, d.name, d.key, inviteNow()) }
	addr, err := next(st)
	if err != nil {
		return Plan{}, err
	}
	egress := d.internet() && st.InternetDevices() == 0
	guard := func(context.Context) error {
		st, err := h.hubState()
		if err != nil {
			return err
		}
		if now, err := next(st); err != nil || now != addr || egress != (d.internet() && st.InternetDevices() == 0) {
			return Refusef("the hub changed since the plan was made, so the device would not get the address %s; start again", addr.Addr())
		}
		return hubRuns()
	}
	argv := append([]string{stepVPNDevice, "add", d.name, addr.Addr().String()}, d.args()...)
	state := h.statePart(func(st vpnhub.State) bool {
		return slices.ContainsFunc(st.Members, func(m vpnhub.Member) bool { return m.Name == d.name && m.Device })
	})
	// The step of the device writes its configuration, which only the output of the change may show.
	state.Commands, state.Live = []Command{{Argv: argv, Builtin: true}}, true
	parts := []recipePart{{vpnPartState, state}, {vpnPartDevicePeer, h.devicePeerPart(d.name)}}
	sentence := deviceSentence(st, d, addr)
	if egress {
		parts = append(parts, h.egressParts(addr.Masked(), true)...)
		sentence += h.egressSentence(addr.Masked(), true)
	}
	return composePlan(sentence, guard, parts), nil
}

func deviceSentence(st vpnhub.State, d deviceArgs, addr netip.Prefix) string {
	key := "qhost makes a key pair for it here as root with wg genkey. The configuration of the device with its private key is shown " +
		"once, as a QR code and as text, and written to a file only where you name one; qhost keeps no copy, and no argument, journal, " +
		"log or state file holds the private key."
	if d.key != "" {
		key = fmt.Sprintf("It uses the public key %s that the app of the device made; the private key stays on the device, and the "+
			"configuration shown has none.", d.key)
	}
	reach := fmt.Sprintf("only the traffic for the network %s goes through the hub", addr.Masked())
	if d.internet() {
		reach = "all its traffic goes through the hub (AllowedIPs " + vpnhub.AllTraffic + "), which forwards its internet traffic to " +
			"the outside and translates its address (NAT), and it asks the DNS server " + d.dns
	}
	return fmt.Sprintf("Add the device %s to your WireGuard network with the address %s. %s qhost records the device with its public key "+
		"in %s, adds it as a peer with the address %s/32 to %s (root only) and reloads %s, so that the running interface takes it at once "+
		"without cutting the other members off. In the configuration of the device, %s; it reaches the hub at %s:%d. Undo takes the "+
		"device out again.", d.name, addr.Addr(), key, vpnhub.StatePath, addr.Addr(), vpnhub.ConfigPath, vpnhub.Unit, reach,
		st.Hub.DNSName, st.Hub.Port)
}

// devicePeerPart adds the device that the state names as a peer to the configuration of the hub and reloads the unit,
// which syncs the running interface with the configuration. Its key is known only after the step that made it, so the
// part records the peer after its commands (Seal).
func (h VPNHost) devicePeerPart(name string) Plan {
	device := func() (vpnhub.Member, bool) {
		st, err := vpnhub.Read(h.statePath())
		i := slices.IndexFunc(st.Members, func(m vpnhub.Member) bool { return m.Name == name && m.Device })
		if err != nil || i < 0 {
			return vpnhub.Member{}, false
		}
		return st.Members[i], true
	}
	return Plan{
		Commands: []Command{{Argv: []string{stepVPNDevice, "peer", name}, Builtin: true}, {Argv: []string{"systemctl", "reload", "--", vpnhub.Unit}}},
		Seal: func(context.Context) (json.RawMessage, error) {
			m, ok := device()
			if !ok {
				return json.RawMessage(noFileState), nil
			}
			return json.Marshal(vpnPeerState{Name: m.Name, Address: m.Address, Key: m.PublicKey, Add: true})
		},
		Check: func(context.Context) error {
			m, ok := device()
			cur, err := captureFile(vpnPath(vpnhub.ConfigPath))
			if !ok || err != nil || !strings.Contains(string(cur.Content), "PublicKey = "+m.PublicKey+"\n") {
				return fmt.Errorf("the device %s is not a peer in %s after the change", name, vpnhub.ConfigPath)
			}
			return nil
		},
	}
}

// inverseDevicePeer takes the peer that the part added off the running interface and out of the configuration; a part
// that recorded no peer added none.
func inverseDevicePeer(ps recipePartState) (Plan, error) {
	if len(ps.State) == 0 || string(ps.State) == "null" || string(ps.State) == noFileState {
		return Plan{}, nil
	}
	var p vpnPeerState
	if err := decodeState(ps.State, &p); err != nil || p.check() != nil || !p.Add {
		return Plan{}, errors.New("the recorded device is not usable")
	}
	p.Add = false
	return Plan{Commands: append(peerPart(vpnPartPeerLive, p).Commands, peerPart(vpnPartPeerConfig, p).Commands...)}, nil
}
