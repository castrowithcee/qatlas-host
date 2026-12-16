package firewall

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"io/fs"
	"net/netip"
	"sort"
	"strconv"
	"strings"
)

// listener is one socket of /proc/net that waits for connections.
type listener struct {
	proto string
	addr  netip.Addr
	port  int
	uid   string
	inode string
}

// procTables are the files read and the state word that means listening: 0A for TCP, and 07 for a UDP socket that
// is bound and not connected.
var procTables = []struct{ file, proto, state string }{
	{"proc/net/tcp", "tcp", "0A"}, {"proc/net/tcp6", "tcp", "0A"},
	{"proc/net/udp", "udp", "07"}, {"proc/net/udp6", "udp", "07"},
}

func readListeners(fsys fs.FS) []listener {
	var out []listener
	for _, t := range procTables {
		data, err := fs.ReadFile(fsys, t.file)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(bytes.NewReader(data))
		sc.Scan() // the head line
		for sc.Scan() {
			f := strings.Fields(sc.Text())
			if len(f) < 10 || f[3] != t.state {
				continue
			}
			addr, port, ok := parseSocketAddr(f[1])
			if ok {
				out = append(out, listener{proto: t.proto, addr: addr, port: port, uid: f[7], inode: f[9]})
			}
		}
	}
	return out
}

// parseSocketAddr reads "0100007F:0016", the address as little-endian words and the port in hex.
func parseSocketAddr(s string) (netip.Addr, int, bool) {
	host, portHex, ok := strings.Cut(s, ":")
	if !ok {
		return netip.Addr{}, 0, false
	}
	b, err := hex.DecodeString(host)
	port, err2 := strconv.ParseUint(portHex, 16, 16)
	if err != nil || err2 != nil || (len(b) != 4 && len(b) != 16) {
		return netip.Addr{}, 0, false
	}
	for i := 0; i+4 <= len(b); i += 4 {
		b[i], b[i+1], b[i+2], b[i+3] = b[i+3], b[i+2], b[i+1], b[i]
	}
	addr, _ := netip.AddrFromSlice(b)
	return addr.Unmap(), int(port), true
}

// userNames reads /etc/passwd into the names of the accounts by number.
func userNames(fsys fs.FS) map[string]string {
	out := map[string]string{}
	data, _ := fs.ReadFile(fsys, "etc/passwd")
	for _, line := range strings.Split(string(data), "\n") {
		if f := strings.Split(line, ":"); len(f) > 2 {
			out[f[2]] = f[0]
		}
	}
	return out
}

// programNames finds the program of each wanted socket from the open files of the processes. Without root only
// the processes of the caller can be seen, so a socket of another account stays without a program.
func programNames(fsys fs.FS, want map[string]bool) map[string]string {
	out := map[string]string{}
	procs, _ := fs.ReadDir(fsys, "proc")
	for _, p := range procs {
		if _, err := strconv.Atoi(p.Name()); err != nil {
			continue
		}
		fds, err := fs.ReadDir(fsys, "proc/"+p.Name()+"/fd")
		if err != nil {
			continue
		}
		for _, fd := range fds {
			target, err := fs.ReadLink(fsys, "proc/"+p.Name()+"/fd/"+fd.Name())
			inode := strings.TrimSuffix(strings.TrimPrefix(target, "socket:["), "]")
			if err != nil || inode == target || !want[inode] {
				continue
			}
			if comm, err := fs.ReadFile(fsys, "proc/"+p.Name()+"/comm"); err == nil {
				out[inode] = strings.TrimSpace(string(comm))
			}
		}
	}
	return out
}

// hostPorts lists the listening sockets. A socket on a port that a container publishes under the same protocol is
// the proxy of its engine, so the container's entry stands for it.
func hostPorts(fsys fs.FS, containers []Container) []Port {
	ls := readListeners(fsys)
	want := map[string]bool{}
	for _, l := range ls {
		want[l.inode] = true
	}
	programs, users := programNames(fsys, want), userNames(fsys)
	published := map[string]bool{}
	for _, c := range containers {
		for _, p := range c.Ports {
			published[p.Protocol+"/"+strconv.Itoa(p.PublicPort)] = true
		}
	}
	var out []Port
	for _, l := range ls {
		if published[l.proto+"/"+strconv.Itoa(l.port)] {
			continue
		}
		user := users[l.uid]
		if user == "" {
			user = "uid " + l.uid
		}
		out = append(out, Port{Protocol: l.proto, Address: l.addr.String(), Port: l.port, Origin: OriginHost,
			Service: programs[l.inode], User: user})
	}
	return out
}

// containerPorts lists the ports the containers publish.
func containerPorts(containers []Container) []Port {
	var out []Port
	for _, c := range containers {
		for _, p := range c.Ports {
			if p.PublicPort == 0 {
				continue
			}
			addr := p.HostIP
			if addr == "" {
				addr = "0.0.0.0"
			}
			out = append(out, Port{Protocol: p.Protocol, Address: addr, Port: p.PublicPort, Origin: OriginContainer,
				Engine: c.Engine, Container: c.Name})
		}
	}
	return out
}

func sortPorts(ports []Port) {
	sort.SliceStable(ports, func(i, j int) bool {
		a, b := ports[i], ports[j]
		if a.Port != b.Port {
			return a.Port < b.Port
		}
		if a.Protocol != b.Protocol {
			return a.Protocol < b.Protocol
		}
		return a.Address < b.Address
	})
}

// hostReach judges a listening socket: a loopback address is reachable from the host only, anything else is up
// to the rules.
func hostReach(p Port, rs *rulesets) (Reach, string) {
	addr, _ := netip.ParseAddr(p.Address)
	if addr.IsLoopback() {
		return ReachLocal, "listens on the host itself only"
	}
	if rs == nil {
		return ReachUnknown, "the rules were not read"
	}
	return rs.reach(addr, p.Protocol, p.Port)
}

// Listening lists the listening sockets of the host as they are, without the program that owns them, the verdict
// of the firewall or the ports of containers, which keeps it cheap enough to run every minute. A socket on a port
// that Docker publishes shows as the proxy of its engine.
func Listening(fsys fs.FS) []Port {
	var out []Port
	for _, l := range readListeners(fsys) {
		out = append(out, Port{Protocol: l.proto, Address: l.addr.String(), Port: l.port, Origin: OriginHost})
	}
	sortPorts(out)
	return out
}

// Published is Listening with the ports the containers publish, which come first of the same port and address. Docker can
// publish a port without a socket on the host.
func Published(fsys fs.FS, containers []Container) []Port {
	out := append(containerPorts(containers), Listening(fsys)...)
	sortPorts(out)
	return out
}
