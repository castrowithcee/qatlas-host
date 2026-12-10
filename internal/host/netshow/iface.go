package netshow

import (
	"io/fs"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// Interface is a network interface with the addresses it holds.
type Interface struct {
	Name     string
	Up       bool
	Loopback bool
	Addrs    []netip.Prefix
}

// Route is a route of the host: where it leads, through which gateway and interface. Default is the route to everywhere.
type Route struct {
	Dest    netip.Prefix
	Gateway netip.Addr
	Iface   string
	Default bool
}

// ReadInterfaces reads the interfaces of the host without root. The virtual ends of containers (veth) are left out:
// there is one for each container and they hold no address.
func ReadInterfaces() ([]Interface, error) {
	list, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var out []Interface
	for _, i := range list {
		if strings.HasPrefix(i.Name, "veth") {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			return nil, err
		}
		it := Interface{Name: i.Name, Up: i.Flags&net.FlagUp != 0, Loopback: i.Flags&net.FlagLoopback != 0}
		for _, a := range addrs {
			if p, err := netip.ParsePrefix(a.String()); err == nil {
				it.Addrs = append(it.Addrs, p)
			}
		}
		out = append(out, it)
	}
	return out, nil
}

// ReadRoutes reads the routes of IPv4 and IPv6 from /proc/net/route and /proc/net/ipv6_route below fsys. The routes
// of the loopback, the link-local and multicast ranges and unreachable routes are left out: they are on every host.
func ReadRoutes(fsys fs.FS) ([]Route, error) {
	v4, err := fs.ReadFile(fsys, "proc/net/route")
	if err != nil {
		return nil, err
	}
	out := parseRoutes4(string(v4))
	// A host without IPv6 has no second file.
	if v6, err := fs.ReadFile(fsys, "proc/net/ipv6_route"); err == nil {
		out = append(out, parseRoutes6(string(v6))...)
	}
	return out, nil
}

func parseRoutes4(data string) []Route {
	var out []Route
	for i, line := range strings.Split(data, "\n") {
		f := strings.Fields(line)
		if i == 0 || len(f) < 8 {
			continue
		}
		dst, e1 := strconv.ParseUint(f[1], 16, 32)
		gw, e2 := strconv.ParseUint(f[2], 16, 32)
		mask, e3 := strconv.ParseUint(f[7], 16, 32)
		if e1 != nil || e2 != nil || e3 != nil || f[0] == "lo" {
			continue
		}
		bits := 0
		for m := uint32(mask); m != 0; m &= m - 1 {
			bits++
		}
		// The kernel prints an address as the number of its bytes read little endian.
		dest, err := netip.AddrFrom4([4]byte{byte(dst), byte(dst >> 8), byte(dst >> 16), byte(dst >> 24)}).Prefix(bits)
		if err != nil {
			continue
		}
		r := Route{Dest: dest, Iface: f[0], Default: bits == 0}
		if gw != 0 {
			r.Gateway = netip.AddrFrom4([4]byte{byte(gw), byte(gw >> 8), byte(gw >> 16), byte(gw >> 24)})
		}
		out = append(out, r)
	}
	return out
}

// parseRoutes6 reads lines of: destination, prefix length (hex), source, source length, next hop, metric, reference
// count, use count, flags, interface. The hex addresses have 32 digits and no colons.
func parseRoutes6(data string) []Route {
	var out []Route
	for _, line := range strings.Split(data, "\n") {
		f := strings.Fields(line)
		if len(f) < 10 || f[9] == "lo" {
			continue
		}
		dst, ok1 := addr6(f[0])
		gw, ok2 := addr6(f[4])
		bits, err := strconv.ParseUint(f[1], 16, 8)
		metric, err2 := strconv.ParseUint(f[5], 16, 32)
		if !ok1 || !ok2 || err != nil || err2 != nil || metric == 0xffffffff {
			continue
		}
		p, err := dst.Prefix(int(bits))
		if err != nil || dst.IsLinkLocalUnicast() || dst.IsMulticast() {
			continue
		}
		r := Route{Dest: p, Iface: f[9], Default: bits == 0}
		if !gw.IsUnspecified() {
			r.Gateway = gw
		}
		out = append(out, r)
	}
	return out
}

func addr6(s string) (netip.Addr, bool) {
	if len(s) != 32 {
		return netip.Addr{}, false
	}
	var b [16]byte
	for i := range b {
		v, err := strconv.ParseUint(s[2*i:2*i+2], 16, 8)
		if err != nil {
			return netip.Addr{}, false
		}
		b[i] = byte(v)
	}
	return netip.AddrFrom16(b), true
}
