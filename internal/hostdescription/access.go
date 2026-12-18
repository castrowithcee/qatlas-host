package hostdescription

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

func (h Host) access(c *collector, a *Access) {
	// Without the privilege the reader opens neither the shadow file nor the keys of the users.
	host := hostadmin.NewHost(false)
	host.PasswdPath, host.GroupPath = h.path("/etc/passwd"), h.path("/etc/group")
	a.Accounts, _ = value(c, "access.accounts", func(context.Context) ([]Account, error) {
		users, err := host.Users()
		return accountsOf(users), err
	})
	a.Groups, _ = value(c, "access.groups", func(context.Context) ([]Group, error) {
		groups, err := host.Groups()
		return groupsOf(groups), err
	})
	a.SSHPorts, _ = value(c, "access.ssh_ports", h.sshPorts)
}

var listenPort = regexp.MustCompile(`:([0-9]{1,5}) \(Stream\)`)

// sshPorts asks the SSH server for its configuration. Where a socket of systemd starts it, as on Ubuntu, that fails
// until the first connection after the start of the host, and the socket names the ports.
func (h Host) sshPorts(ctx context.Context) ([]int, error) {
	out, err := h.Run(ctx, "sshd", "-T")
	if err == nil {
		if ports := hostadmin.ParseSSHEffective(out).Ports; len(ports) > 0 {
			return ports, nil
		}
		return nil, errForm
	}
	socket, sockErr := h.Run(ctx, "systemctl", "show", "ssh.socket", "--property=Listen")
	if sockErr != nil {
		return nil, err
	}
	var ports []int
	for _, m := range listenPort.FindAllStringSubmatch(string(socket), -1) {
		if p, _ := strconv.Atoi(m[1]); !slices.Contains(ports, p) {
			ports = append(ports, p)
		}
	}
	if len(ports) == 0 {
		return nil, err
	}
	return ports, nil
}

func (h Host) network(c *collector, n *Network) {
	n.Interfaces, _ = value(c, "network.interfaces", func(context.Context) ([]Interface, error) {
		list, err := h.Interfaces()
		out := []Interface{}
		for _, i := range list {
			if i.Loopback || len(i.Addrs) == 0 {
				continue
			}
			item := Interface{Name: i.Name}
			for _, a := range i.Addrs {
				item.Addresses = append(item.Addresses, a.String())
			}
			out = append(out, item)
		}
		return out, err
	})
	report, ok := value(c, "network.firewall", func(ctx context.Context) (firewall.Report, error) {
		r := firewall.Read(ctx, h.firewall(), nil)
		return r, ctx.Err()
	})
	if !ok {
		c.lost("network.open_ports", c.missing[len(c.missing)-1].Reason)
		return
	}
	n.Firewall = &Firewall{Tool: string(report.Kind), DockerBackend: report.DockerBackend, Containers: report.ContainerFirewall}
	if rules, ok := value(c, "network.firewall.rules", func(ctx context.Context) (firewall.RuleList, error) {
		list, state := firewall.ReadRuleList(ctx, h.firewall())
		if state != firewall.RulesRead {
			return list, errors.New("the rules were not read")
		}
		return list, ctx.Err()
	}); ok {
		n.Firewall.Rules = &rules
	}
	n.Ports = []Port{}
	for _, p := range report.Ports {
		n.Ports = append(n.Ports, Port{Protocol: p.Protocol, Address: p.Address, Port: p.Port, Origin: p.Origin, Account: p.User, Reach: string(p.Reach)})
	}
}

// ufwComment is the comment at the end of a rule in the list of ufw, free text of an admin.
var ufwComment = regexp.MustCompile(`(?m)\s+# .*$`)

// runFirewall is Run without the comments of ufw, which the reader of its rules would take for a part of the sender.
func (h Host) runFirewall(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := h.Run(ctx, name, args...)
	if name == "ufw" {
		out = ufwComment.ReplaceAll(bytes.ReplaceAll(out, []byte("\r"), nil), nil)
	}
	return out, err
}

func (h Host) qhost(c *collector, q *Qhost) {
	q.Version = h.Version
	q.Areas, _ = value(c, "qhost.areas", func(context.Context) (map[string]bool, error) {
		out := map[string]bool{}
		for _, a := range areas.Known {
			on, _, err := areas.Enabled(h.path(areas.FilePath), a, func() bool { return a == areas.Deploy && h.DeployPresent() })
			if err != nil {
				return nil, err
			}
			out[a] = on
		}
		return out, nil
	})
	q.DeployServices, _ = value(c, "qhost.deploy_services", func(context.Context) ([]string, error) {
		out := []string{}
		if deploysetup.Installed(h.Root) {
			out = append(out, control.EngineSystem)
		}
		list, err := deploysetup.Instances(h.Root)
		for _, i := range list {
			out = append(out, rootlessEngine+i.User())
		}
		return out, err
	})
	q.Stations, _ = value(c, "qhost.control_stations", h.stations)
	q.ControlledHosts, _ = value(c, "qhost.controlled_hosts", h.controlledHosts)
}

// stations lists the ID and role of each station; of its line in the key file nothing else is taken.
func (h Host) stations(context.Context) ([]Station, error) {
	out := []Station{}
	for _, a := range control.StationAccounts() {
		keys, _, err := stationkeys.Read(h.path(a.Home()), a.Role, h.KeyOwner)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, k := range keys {
			out = append(out, Station{ID: k.ID, Role: a.Role})
		}
	}
	return out, nil
}

func (h Host) controlledHosts(context.Context) ([]string, error) {
	out := []string{}
	dir := h.path("/var/lib/qhost")
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	list, err := pairings.Open(pairings.Folder(dir)).List()
	if err != nil {
		return nil, err
	}
	for _, p := range list {
		address := p.Address
		if address == "" && p.Relay != nil {
			address = p.Relay.Machine // reached over qrelay only
		}
		name, err := plain(address)
		if err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, nil
}
