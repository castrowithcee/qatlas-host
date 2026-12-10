// Package vpndetect finds the VPNs of this host, whoever set them up: the WireGuard interfaces with their
// configurations in /etc/wireguard and their peers, and the clients of NetBird, Tailscale and Headscale. It only
// reads. The configurations and peers of WireGuard need root; without root it shows what the interfaces tell every
// user. No private or preshared key is kept: the configuration yields only the public key, and of the output of
// "wg show all dump" only the public fields are read.
package vpndetect

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// Source is how the host is read. Tests replace its parts.
type Source struct {
	// FS is the root of the host: sys/class/net, etc/wireguard, proc and etc/headscale are read from it.
	FS fs.FS
	// Root says the process runs as root, so the configurations and wg can be read.
	Root bool
	// Addresses returns the addresses of an interface.
	Addresses func(iface string) ([]netip.Prefix, error)
	// WGDump runs "wg show all dump" as root.
	WGDump func(ctx context.Context) ([]byte, error)
	// Netbird and Tailscale read their clients as the network area does; Unit returns the ActiveState of a systemd
	// unit, "" when systemd does not know it.
	Netbird   func() (recipe.NetbirdStatus, error)
	Tailscale func(ctx context.Context) (recipe.TailscaleStatus, error)
	Unit      func(ctx context.Context, unit string) (string, error)
}

// Peer is a peer of a WireGuard interface, from its configuration and, with root, from the running interface.
type Peer struct {
	PublicKey  string
	AllowedIPs []netip.Prefix
	// Endpoint is the one of the configuration, else the one the running interface learned.
	Endpoint string
	// LastContact is the latest handshake in unix seconds, 0 for never; -1 when it cannot be read.
	LastContact int64
}

// WireGuard is one interface or configuration of WireGuard.
type WireGuard struct {
	Name      string
	Up        bool
	Addresses []netip.Prefix
	// Led is the interface of qhost itself.
	Led bool
	// Config says a configuration was read; Problem says why none was, or why it cannot be read.
	Config     bool
	Problem    string
	ListenPort int
	PublicKey  string
	// Role is what the configuration looks like; empty without one.
	Role  vpnhub.Role
	Peers []Peer
	// Takeover is set when the configuration fits the model of qhost; Reason says why it does not.
	Takeover *vpnhub.Takeover
	Reason   string
	// live are the public keys of the peers of the running interface.
	live []string
}

// WireGuards reads every WireGuard interface and configuration of the host, sorted by name. The interface of NetBird is
// left out: it is shown as NetBird.
func WireGuards(ctx context.Context, src Source) []WireGuard {
	byName := map[string]*WireGuard{}
	add := func(name string) *WireGuard {
		if byName[name] == nil {
			byName[name] = &WireGuard{Name: name, Led: name == vpnhub.Interface}
		}
		return byName[name]
	}
	for _, name := range liveInterfaces(src.FS) {
		w := add(name)
		w.Up = true
		w.Addresses, _ = src.Addresses(name)
	}
	if src.Root {
		for _, name := range configNames(src.FS) {
			add(name).readConfig(src.FS)
		}
		if src.WGDump != nil {
			if out, err := src.WGDump(ctx); err == nil {
				applyDump(out, byName)
				clear(out) // the dump holds the private keys
				refuseUnsavedPeers(byName)
			}
		}
	}
	delete(byName, recipe.NetbirdInterface)
	var out []WireGuard
	for _, w := range byName {
		if !src.Root {
			w.Problem = "needs root: run it with sudo to read the configuration and the peers"
		}
		out = append(out, *w)
	}
	slices.SortFunc(out, func(a, b WireGuard) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// liveInterfaces are the interfaces whose kernel device type is wireguard; every user may read it.
func liveInterfaces(fsys fs.FS) []string {
	entries, _ := fs.ReadDir(fsys, "sys/class/net")
	var out []string
	for _, e := range entries {
		data, err := fs.ReadFile(fsys, "sys/class/net/"+e.Name()+"/uevent")
		if err == nil && vpnhub.CheckInterfaceName(e.Name()) == nil && slices.Contains(strings.Split(string(data), "\n"), "DEVTYPE=wireguard") {
			out = append(out, e.Name())
		}
	}
	return out
}

// configNames are the interfaces with a configuration of wg-quick; the folder is root only.
func configNames(fsys fs.FS) []string {
	entries, _ := fs.ReadDir(fsys, strings.TrimPrefix(vpnhub.ConfigDir, "/"))
	var out []string
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".conf")
		if ok && e.Type().IsRegular() && vpnhub.CheckInterfaceName(name) == nil {
			out = append(out, name)
		}
	}
	return out
}

func (w *WireGuard) readConfig(fsys fs.FS) {
	data, err := readLimited(fsys, strings.TrimPrefix(vpnhub.ConfigPathOf(w.Name), "/"))
	if err != nil {
		w.Problem = "the configuration cannot be read: " + err.Error()
		return
	}
	defer clear(data) // it holds the private key
	c, err := vpnhub.ParseWGConfig(data)
	if err != nil {
		w.Problem = "the configuration is not valid: " + err.Error()
		return
	}
	w.Config, w.ListenPort, w.PublicKey, w.Role = true, c.ListenPort, c.PublicKey, c.Role()
	if len(w.Addresses) == 0 {
		w.Addresses = c.Addresses
	}
	for _, p := range c.Peers {
		w.Peers = append(w.Peers, Peer{PublicKey: p.PublicKey, AllowedIPs: p.AllowedIPs, Endpoint: p.Endpoint, LastContact: -1})
	}
	switch t, err := vpnhub.CheckTakeover(c); {
	case w.Led:
		w.Reason = "qhost leads it already"
	case err != nil:
		w.Reason = err.Error()
	default:
		w.Takeover = &t
	}
}

func readLimited(fsys fs.FS, name string) ([]byte, error) {
	f, err := fsys.Open(name)
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return nil, pe.Err // the path is known to the caller; keep only the cause
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, vpnhub.MaxForeignConfig+1))
	if err != nil {
		return nil, err
	}
	return data, nil
}

// applyDump adds what the running interfaces know: the port, the public key and per peer its endpoint and latest
// handshake. A line of an interface has five fields, the second its private key, which is never read; a line of a
// peer has nine, the third its preshared key, which is never read either.
func applyDump(out []byte, byName map[string]*WireGuard) {
	for _, line := range bytes.Split(out, []byte("\n")) {
		f := strings.Split(string(line), "\t")
		w := byName[f[0]]
		if w == nil || (len(f) != 5 && len(f) != 9) {
			continue
		}
		if len(f) == 5 {
			if w.PublicKey == "" && vpnhub.CheckKey(f[2]) == nil {
				w.PublicKey = f[2]
			}
			if port, err := strconv.Atoi(f[3]); err == nil && w.ListenPort == 0 && port > 0 && port < 65536 {
				w.ListenPort = port
			}
			continue
		}
		if vpnhub.CheckKey(f[1]) != nil {
			continue
		}
		w.live = append(w.live, f[1])
		w.livePeer(f[1], f[3], f[4], f[5])
	}
}

// refuseUnsavedPeers takes the takeover away from a running interface with peers that its configuration does not hold.
func refuseUnsavedPeers(byName map[string]*WireGuard) {
	for _, w := range byName {
		if w.Takeover == nil {
			continue
		}
		if err := w.Takeover.CheckLivePeers(w.Name, w.live); err != nil {
			w.Takeover, w.Reason = nil, err.Error()
		}
	}
}

func (w *WireGuard) livePeer(key, endpoint, allowed, handshake string) {
	i := slices.IndexFunc(w.Peers, func(p Peer) bool { return p.PublicKey == key })
	if i < 0 {
		p := Peer{PublicKey: key, LastContact: -1}
		for _, s := range strings.Split(allowed, ",") {
			if pfx, err := netip.ParsePrefix(s); err == nil {
				p.AllowedIPs = append(p.AllowedIPs, pfx)
			}
		}
		w.Peers = append(w.Peers, p)
		i = len(w.Peers) - 1
	}
	if ap, err := netip.ParseAddrPort(endpoint); err == nil && w.Peers[i].Endpoint == "" {
		w.Peers[i].Endpoint = ap.String()
	}
	if n, err := strconv.ParseInt(handshake, 10, 64); err == nil && n >= 0 {
		w.Peers[i].LastContact = n
	}
}
