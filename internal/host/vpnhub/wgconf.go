package vpnhub

import (
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A configuration of wg-quick that qhost did not write is foreign data. It is read strictly and only for the fields
// qhost needs: the private key only yields the public key and is dropped at once, a preshared key is skipped, and an
// error names the line, never its content.

// MaxForeignConfig bounds a configuration that is read.
const MaxForeignConfig = 64 << 10

// ConfigDir holds the configurations of wg-quick, one per interface.
const ConfigDir = "/etc/wireguard"

var interfaceName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,14}$`)

// CheckInterfaceName refuses what wg-quick does not take as the name of an interface, and a name that starts with a
// dash or a dot.
func CheckInterfaceName(s string) error {
	if !interfaceName.MatchString(s) {
		return fmt.Errorf("%q is not the name of a WireGuard interface: 1 to 15 letters, digits, dots, dashes and underscores, such as wg0", s)
	}
	return nil
}

// UnitOf is the unit of wg-quick that brings the interface up.
func UnitOf(iface string) string { return unitTemplate + iface + ".service" }

// ConfigPathOf is the configuration of wg-quick for the interface.
func ConfigPathOf(iface string) string { return ConfigDir + "/" + iface + ".conf" }

// WGConfig is what qhost keeps of a configuration of wg-quick. It holds no private and no preshared key.
type WGConfig struct {
	Addresses  []netip.Prefix
	ListenPort int
	// PublicKey is derived from the private key; empty when the configuration has none.
	PublicKey string
	Peers     []WGPeer
	// Foreign names the settings that wg-quick knows but qhost does not lead, such as PostUp.
	Foreign []string
}

// WGPeer is a peer of a configuration.
type WGPeer struct {
	PublicKey  string
	AllowedIPs []netip.Prefix
	// Endpoint is host:port as written, empty when the peer has none.
	Endpoint string
}

// foreignSettings are the settings of [Interface] that wg-quick knows and qhost keeps but does not lead.
var foreignSettings = map[string]string{"dns": "DNS", "table": "Table", "fwmark": "FwMark", "preup": "PreUp", "postup": "PostUp",
	"predown": "PreDown", "postdown": "PostDown", "saveconfig": "SaveConfig"}

// ParseWGConfig reads a configuration of wg-quick.
func ParseWGConfig(data []byte) (WGConfig, error) {
	if len(data) > MaxForeignConfig {
		return WGConfig{}, fmt.Errorf("the configuration is larger than %d bytes", MaxForeignConfig)
	}
	var c WGConfig
	section, seen := "", false
	for i, raw := range strings.Split(string(data), "\n") {
		line, _, _ := strings.Cut(raw, "#")
		line = strings.TrimSpace(line)
		var err error
		switch {
		case line == "":
		case strings.EqualFold(line, "[Interface]") && !seen:
			section, seen = "interface", true
		case strings.EqualFold(line, "[Peer]"):
			section = "peer"
			c.Peers = append(c.Peers, WGPeer{})
		case strings.HasPrefix(line, "["):
			err = errors.New("is no section of WireGuard or repeats [Interface]")
		default:
			err = c.set(section, line)
		}
		if err != nil {
			return WGConfig{}, fmt.Errorf("line %d %v", i+1, err)
		}
	}
	if !seen {
		return WGConfig{}, errors.New("the configuration has no section [Interface]")
	}
	keys := map[string]bool{c.PublicKey: c.PublicKey != ""}
	for _, p := range c.Peers {
		if p.PublicKey == "" || keys[p.PublicKey] {
			return WGConfig{}, errors.New("a peer has no public key, or one that the interface or another peer has")
		}
		keys[p.PublicKey] = true
	}
	return c, nil
}

func (c *WGConfig) set(section, line string) error {
	k, v, ok := strings.Cut(line, "=")
	if !ok || section == "" {
		return errors.New("is no setting of a section")
	}
	k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
	if section == "peer" {
		return c.Peers[len(c.Peers)-1].set(k, v)
	}
	var err error
	switch k {
	case "address":
		var ps []netip.Prefix
		if ps, err = prefixList(v); err == nil {
			c.Addresses = append(c.Addresses, ps...)
		}
	case "listenport":
		c.ListenPort, err = portOf(v)
	case "privatekey":
		if c.PublicKey, err = PublicKey(v); err != nil {
			err = errors.New("holds a private key that is not valid")
		}
	case "mtu":
		_, err = strconv.ParseUint(v, 10, 16)
	default:
		name, known := foreignSettings[k]
		if !known {
			return errors.New("holds a setting that wg-quick does not know")
		}
		if !slices.Contains(c.Foreign, name) {
			c.Foreign = append(c.Foreign, name)
		}
	}
	if err != nil {
		return errors.New("holds a value that is not valid")
	}
	return nil
}

func (p *WGPeer) set(k, v string) error {
	var err error
	switch k {
	case "publickey":
		p.PublicKey, err = v, CheckKey(v)
	case "presharedkey": // skipped: a secret that qhost neither needs nor keeps
	case "allowedips":
		var ps []netip.Prefix
		if ps, err = prefixList(v); err == nil {
			p.AllowedIPs = append(p.AllowedIPs, ps...)
		}
	case "endpoint":
		p.Endpoint, err = v, checkEndpoint(v)
	case "persistentkeepalive":
		if v != "off" {
			_, err = strconv.ParseUint(v, 10, 16)
		}
	default:
		return errors.New("holds a setting of a peer that wg-quick does not know")
	}
	if err != nil {
		return errors.New("holds a value that is not valid")
	}
	return nil
}

// prefixList reads a list of addresses split by commas; an address without a length is a single address.
func prefixList(v string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, s := range strings.Split(v, ",") {
		s = strings.TrimSpace(s)
		p, err := netip.ParsePrefix(s)
		if a, aerr := netip.ParseAddr(s); aerr == nil {
			p, err = netip.PrefixFrom(a, a.BitLen()), nil
		}
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func portOf(v string) (int, error) {
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != v {
		return 0, errors.New("not a port")
	}
	return n, nil
}

var hostLabels = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,252})$`)

// checkEndpoint accepts host:port with a name or an IPv4 address, and [IPv6]:port.
func checkEndpoint(v string) error {
	if ap, err := netip.ParseAddrPort(v); err == nil && ap.Port() != 0 {
		return nil
	}
	host, port, ok := cutLast(v, ":")
	if _, err := portOf(port); !ok || err != nil || !hostLabels.MatchString(host) {
		return errors.New("not an endpoint")
	}
	return nil
}

func cutLast(s, sep string) (string, string, bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+len(sep):], true
}

// Role is what a configuration looks like.
type Role string

const (
	// RoleHub listens on a port and has peers without an endpoint.
	RoleHub Role = "hub"
	// RoleMember has one peer, with an endpoint.
	RoleMember Role = "member"
	// RoleOther is neither.
	RoleOther Role = "other"
)

// Role says what the configuration looks like, before any check whether it fits the model of qhost.
func (c WGConfig) Role() Role {
	switch n := c.withEndpoint(); {
	case len(c.Peers) == 1 && n == 1:
		return RoleMember
	case c.ListenPort > 0 && n == 0:
		return RoleHub
	}
	return RoleOther
}

func (c WGConfig) withEndpoint() int {
	n := 0
	for _, p := range c.Peers {
		if p.Endpoint != "" {
			n++
		}
	}
	return n
}
