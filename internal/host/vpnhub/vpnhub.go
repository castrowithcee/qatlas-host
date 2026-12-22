// Package vpnhub holds what the own WireGuard network is: the settings of its hub with their checks, the
// configuration of the interface of the hub and of a member, the invitation and the answer by which a host joins,
// the check of the network against the routes of the host and the state file /etc/qhost/vpn.json. It reads and
// changes nothing on the host by itself; the host change actions of hostchange do. No private key is ever part of a
// setting, a text or the state: it exists only in the configuration file of the host that made it.
package vpnhub

import (
	"fmt"
	"io/fs"
	"math/bits"
	"net/netip"
	"strconv"
	"strings"
)

const (
	// Interface is the name of the WireGuard interface of the hub. It is one fixed name, so a host is the hub once;
	// the unit is wg-quick@qhost0 and the configuration /etc/wireguard/qhost0.conf.
	Interface = "qhost0"
	// DefaultNetwork is the network of the VPN when none is given: a private /24 that neither Docker (172.17), Podman
	// (10.88), Tailscale (100.64) nor the usual home and office networks use.
	DefaultNetwork = "10.99.0.0/24"
	// DefaultPort is the UDP port of WireGuard.
	DefaultPort = 51820
	// unitTemplate is the template of the units of wg-quick, one instance per interface.
	unitTemplate = "wg-quick@"
	// Unit is the systemd unit that brings the interface up.
	Unit = unitTemplate + Interface + ".service"
	// FirewallReason is the reason of the rule that opens the port.
	FirewallReason = "WireGuard"
	// RouteComment is the comment of the forwarding rule in ufw and the description of the policy in firewalld.
	RouteComment = "WireGuard VPN forwarding"
)

// Paths of the files of the hub. Root is put in front by the caller where a test needs another root.
const (
	ConfigPath = ConfigDir + "/" + Interface + ".conf"
	SysctlPath = "/etc/sysctl.d/90-qhost-vpn.conf"
	StatePath  = "/etc/qhost/vpn.json"
)

// SysctlContent turns on forwarding of IPv4 so that members reach each other through the hub.
const SysctlContent = "# Written by qhost for the WireGuard hub: members reach each other through this host.\nnet.ipv4.ip_forward = 1\n"

// Settings are the choices of an admin for the hub.
type Settings struct {
	// DNSName is the name members connect to, so a move of the hub does not touch their devices.
	DNSName string
	// Network is the private network of the VPN, masked to its network address.
	Network netip.Prefix
	// Port is the UDP port the hub listens on.
	Port int
}

// ParseSettings checks the choices. An empty network or port means the default; the DNS name is required.
func ParseSettings(dnsName, network, port string) (Settings, error) {
	name, err := CheckDNSName(dnsName)
	if err != nil {
		return Settings{}, err
	}
	if network == "" {
		network = DefaultNetwork
	}
	pfx, err := CheckNetwork(network)
	if err != nil {
		return Settings{}, err
	}
	n := DefaultPort
	if port != "" {
		if n, err = strconv.Atoi(port); err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return Settings{}, fmt.Errorf("%q is not a port: use a number from 1 to 65535", port)
		}
	}
	return Settings{DNSName: name, Network: pfx, Port: n}, nil
}

// CheckDNSName returns the name in lower case, or refuses what is no DNS name with a dot that the members could look up.
func CheckDNSName(s string) (string, error) {
	s = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s), "."))
	if s == "" {
		return "", fmt.Errorf("the DNS name of the hub is required, for example vpn.example.org")
	}
	if _, err := netip.ParseAddr(s); err == nil {
		return "", fmt.Errorf("%q is an IP address: use a DNS name, so that a move of the hub does not touch the devices", s)
	}
	labels := strings.Split(s, ".")
	if len(s) > 253 || len(labels) < 2 {
		return "", fmt.Errorf("%q is not a DNS name with a dot, for example vpn.example.org", s)
	}
	for _, l := range labels {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' || strings.Trim(l, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
			return "", fmt.Errorf("%q is not a DNS name: letters, digits and dashes in parts between dots", s)
		}
	}
	return s, nil
}

// CheckNetwork returns the private IPv4 network of the VPN: written as its network address with a length from /16 to /29.
func CheckNetwork(s string) (netip.Prefix, error) {
	p, err := netip.ParsePrefix(s)
	switch {
	case err != nil || !p.Addr().Is4():
		return netip.Prefix{}, fmt.Errorf("%q is not an IPv4 network such as %s", s, DefaultNetwork)
	case !p.Addr().IsPrivate():
		return netip.Prefix{}, fmt.Errorf("%s is not a private network: use 10.0.0.0/8, 172.16.0.0/12 or 192.168.0.0/16", s)
	case p.Bits() < 16 || p.Bits() > 29:
		return netip.Prefix{}, fmt.Errorf("%s has a length of /%d: use /16 to /29, so that the network is not too large and has room for members", s, p.Bits())
	case p.Masked() != p:
		return netip.Prefix{}, fmt.Errorf("%s is not written as a network address: did you mean %s?", s, p.Masked())
	}
	return p, nil
}

// HubAddress is the address of the hub in its network: the first one after the network address.
func (s Settings) HubAddress() netip.Prefix {
	return netip.PrefixFrom(s.Network.Addr().Next(), s.Network.Bits())
}

// Config is the configuration file of the interface. Peers are added when members join.
func (s Settings) Config(privateKey string) []byte {
	return []byte(fmt.Sprintf("# Written by qhost for the WireGuard hub. Peers are added by qhost.\n[Interface]\nAddress = %s\nListenPort = %d\nPrivateKey = %s\n",
		s.HubAddress(), s.Port, privateKey))
}

// ReadRoutes reads the IPv4 routes of the host from proc/net/route of fsys, without the default route.
func ReadRoutes(fsys fs.FS) ([]netip.Prefix, error) {
	data, err := fs.ReadFile(fsys, "proc/net/route")
	if err != nil {
		return nil, err
	}
	var out []netip.Prefix
	for i, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if i == 0 || len(f) < 8 {
			continue
		}
		dst, err1 := strconv.ParseUint(f[1], 16, 32)
		mask, err2 := strconv.ParseUint(f[7], 16, 32)
		if err1 != nil || err2 != nil || mask == 0 {
			continue
		}
		// The kernel prints the address as the number of its bytes read little endian.
		a := netip.AddrFrom4([4]byte{byte(dst), byte(dst >> 8), byte(dst >> 16), byte(dst >> 24)})
		if p, err := a.Prefix(bits.OnesCount32(uint32(mask))); err == nil {
			out = append(out, p)
		}
	}
	return out, nil
}

// CheckOverlap refuses a network that overlaps a route of the host: the VPN would cut it off from, or shadow, a
// network the host already reaches.
func CheckOverlap(network netip.Prefix, routes []netip.Prefix) error {
	for _, r := range routes {
		if r.Overlaps(network) {
			return fmt.Errorf("the network %s overlaps the route %s of this host; choose another private network", network, r)
		}
	}
	return nil
}
