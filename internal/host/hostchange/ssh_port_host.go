package hostchange

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// refusePortUnsafe refuses a host where the drop-in would not decide the ports alone or sshd could not listen on a
// new port.
func (h SSHHost) refusePortUnsafe(ctx context.Context) error {
	if err := h.refuseNoDropIn(SSHPortDropIn); err != nil {
		return err
	}
	if data, err := fs.ReadFile(h.Env.FS, "sys/fs/selinux/enforce"); err == nil && strings.TrimSpace(string(data)) == "1" {
		return Refusef("SELinux is enforcing on this host, and sshd may listen only on ports of the type ssh_port_t; qhost does " +
			"not change the SELinux policy, so change the port by hand after 'semanage port -a -t ssh_port_t -p tcp <port>'")
	}
	return h.refusePortSetElsewhere()
}

// refusePortSetElsewhere refuses when sshd_config or another drop-in sets Port or ListenAddress: sshd takes every Port
// line of every file, so the drop-in of qhost could add a port but never drop one set there.
func (h SSHHost) refusePortSetElsewhere() error {
	files, _ := filepath.Glob(h.Root + sshDropInDir + "/*.conf")
	for _, path := range append([]string{h.Root + sshConfig}, files...) {
		if path == h.Root+SSHPortDropIn {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return Refusef("%s cannot be read: %v", strings.TrimPrefix(path, h.Root), err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			f := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' || r == '=' })
			if len(f) > 0 && (strings.EqualFold(f[0], "Port") || strings.EqualFold(f[0], "ListenAddress")) {
				return Refusef("%s sets %s in line %d; qhost changes the port only when its drop-in %s is the one place that "+
					"sets it, so comment that line out first", strings.TrimPrefix(path, h.Root), f[0], i+1, SSHPortDropIn)
			}
		}
	}
	return nil
}

// socketMode tells whether ssh.socket starts SSH, as on Ubuntu from 22.10, or ssh.service runs it.
func (h SSHHost) socketMode(ctx context.Context) (bool, error) {
	if out, _ := h.Env.Run(ctx, "systemctl", "is-active", "ssh.socket"); strings.TrimSpace(string(out)) == "active" {
		return true, nil
	}
	if out, _ := h.Env.Run(ctx, "systemctl", "show", "-p", "LoadState", "--value", "ssh.service"); strings.TrimSpace(string(out)) == "loaded" {
		return false, nil
	}
	return false, Refusef("systemd runs neither ssh.socket nor ssh.service on this host; qhost changes the port of SSH on " +
		"Debian and Ubuntu, where SSH runs as one of them")
}

// sshUnit names the systemd unit that runs SSH: ssh on Debian and Ubuntu, also where ssh.socket starts it, sshd on the
// RHEL family.
func (h SSHHost) sshUnit(ctx context.Context) (string, error) {
	for _, unit := range []string{"ssh", "sshd"} {
		if out, _ := h.Env.Run(ctx, "systemctl", "show", "-p", "LoadState", "--value", unit+".service"); strings.TrimSpace(string(out)) == "loaded" {
			return unit, nil
		}
	}
	return "", Refusef("systemd has neither ssh.service nor sshd.service on this host, so qhost cannot reload SSH")
}

// sshdPorts are the ports in the configuration of sshd, sorted.
func (h SSHHost) sshdPorts(ctx context.Context) ([]int, error) {
	out, err := h.Env.Run(ctx, "sshd", "-T")
	ports := hostadmin.ParseSSHEffective(out).Ports
	if err != nil || len(ports) == 0 {
		return nil, Refusef("the ports of the SSH server cannot be read with sshd -T")
	}
	slices.Sort(ports)
	return slices.Compact(ports), nil
}

// sshListen is one address ssh.socket listens on.
type sshListen struct {
	host string
	port int
}

// socketListens reads where ssh.socket listens. Anything but an address with a port is refused, since qhost could
// not move it to another port.
func (h SSHHost) socketListens(ctx context.Context) ([]sshListen, error) {
	out, err := h.Env.Run(ctx, "systemctl", "show", "-p", "Listen", "--value", "ssh.socket")
	if err != nil {
		return nil, Refusef("the addresses of ssh.socket cannot be read with systemctl show")
	}
	var listens []sshListen
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		addr, ok := strings.CutSuffix(strings.TrimPrefix(strings.TrimSpace(line), "Listen="), " (Stream)")
		i := strings.LastIndexByte(addr, ':')
		port, err := strconv.Atoi(addr[i+1:])
		if !ok || i <= 0 || err != nil {
			return nil, Refusef("ssh.socket listens on %q, which is no address with a port; qhost leaves such a socket as it is", line)
		}
		listens = append(listens, sshListen{host: addr[:i], port: port})
	}
	return listens, nil
}

// socketHosts are the addresses ssh.socket listens on, once each, when it listens on the ports of sshd_config.
func (h SSHHost) socketHosts(ctx context.Context, ports []int) ([]string, error) {
	listens, err := h.socketListens(ctx)
	if err != nil {
		return nil, err
	}
	if got := listenPorts(listens); !slices.Equal(got, ports) {
		return nil, Refusef("ssh.socket listens on the ports %v, but the configuration of sshd names %v; qhost changes the port "+
			"only when both agree", got, ports)
	}
	var hosts []string
	for _, l := range listens {
		if !slices.Contains(hosts, l.host) {
			hosts = append(hosts, l.host)
		}
	}
	return hosts, nil
}

func listenPorts(listens []sshListen) []int {
	var ports []int
	for _, l := range listens {
		ports = append(ports, l.port)
	}
	slices.Sort(ports)
	return slices.Compact(ports)
}

// refuseClosedInFirewall refuses a new port that ufw or firewalld, where it leads the firewall, does not let in yet:
// nobody could log in on it. Another firewall or none is left to the admin, as the sentence of the action says.
func (h SSHHost) refuseClosedInFirewall(ctx context.Context, port int) error {
	env := hostfirewall.Env{FS: h.Env.FS, Run: h.Env.Run}
	var name string
	switch {
	case hostfirewall.PleskLeads(env.FS):
		return nil
	case hostfirewall.UFWEnabled(ctx, env):
		rules, err := hostfirewall.ReadUFWRules(env.FS)
		if err != nil {
			return Refusef("the rules of ufw cannot be read: %v", err)
		}
		for _, r := range rules {
			if r.Everyone && r.Low <= port && port <= r.High && (r.Protocol == "" || r.Protocol == "tcp") {
				return nil
			}
		}
		name = "ufw"
	case hostfirewall.FirewalldLeads(ctx, env):
		zone, err := hostfirewall.FirewalldDefaultZone(ctx, env)
		if err != nil {
			return Refusef("the zone of firewalld cannot be read: %v", err)
		}
		open, err := hostfirewall.FirewalldLetsIn(ctx, env, zone, port)
		if err != nil {
			return Refusef("the zone of firewalld cannot be read: %v", err)
		}
		if open {
			return nil
		}
		name = "firewalld"
	default:
		return nil
	}
	return Refusef("%s leads the firewall and does not let port %d (tcp) in yet, so nobody could log in on it; open it first "+
		"with 'sudo qhost host apply firewall.open %d tcp %q'", name, port, port, SSHPortReason)
}

// tcpListening are the TCP ports something on the host listens on, from proc/net in fsys.
func tcpListening(fsys fs.FS) map[int]bool {
	used := map[int]bool{}
	for _, name := range []string{"proc/net/tcp", "proc/net/tcp6"} {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			f := strings.Fields(line)
			if len(f) < 4 || f[3] != "0A" { // 0A is LISTEN
				continue
			}
			if _, hex, ok := strings.Cut(f[1], ":"); ok {
				if p, err := strconv.ParseUint(hex, 16, 16); err == nil {
					used[int(p)] = true
				}
			}
		}
	}
	return used
}

// SSHPortLow and SSHPortHigh bound the port qhost suggests for SSH: above the ports services commonly use and below
// 32768, where Linux starts to hand out ports to outgoing connections.
const (
	SSHPortLow  = 10000
	SSHPortHigh = 32767
)

// knownPorts are ranges between SSHPortLow and SSHPortHigh that scanners try or a common service uses by default.
var knownPorts = [][2]int{
	{10000, 10000},                                                 // Webmin
	{10022, 10022}, {20022, 20022}, {22022, 22022}, {22222, 22222}, // other ports of SSH that scanners try
	{10050, 10051},                 // Zabbix
	{10080, 10080}, {10443, 10443}, // other ports of web servers
	{10250, 10259},                                 // Kubernetes
	{11111, 11111}, {12345, 12346}, {23456, 23456}, // easy to guess, and NetBus
	{11211, 11211},                 // Memcached
	{15672, 15672}, {25672, 25672}, // RabbitMQ
	{16992, 16995},                 // Intel AMT
	{19999, 19999},                 // Netdata
	{20000, 20000},                 // Usermin
	{25565, 25565},                 // Minecraft
	{27015, 27015},                 // Steam game servers
	{27017, 27019}, {28017, 28017}, // MongoDB
	{30000, 32767}, // NodePorts of Kubernetes, which the firewall rules of kube-proxy take over without a listening socket
}

func knownPort(p int) bool {
	return slices.ContainsFunc(knownPorts, func(r [2]int) bool { return r[0] <= p && p <= r[1] })
}

// SuggestSSHPort picks a random port for SSH between SSHPortLow and SSHPortHigh that is no known port and on which
// nothing listens over TCP. fsys is the root file system, of which it reads proc/net without needing root; pick
// returns a number from 0 to n-1, such as rand.IntN.
func SuggestSSHPort(fsys fs.FS, pick func(n int) int) (int, error) {
	used := tcpListening(fsys)
	for range 1000 {
		p := SSHPortLow + pick(SSHPortHigh-SSHPortLow+1)
		if !knownPort(p) && !used[p] {
			return p, nil
		}
	}
	return 0, errors.New("no free port for SSH was found")
}
