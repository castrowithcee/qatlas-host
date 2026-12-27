package hostchange

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// What the comparison of a profile asks about the firewall before it offers a step. The answers come from the rules of the
// actions themselves, which check them again when they run. Nothing here changes the host.

// Refusal says why the firewall action would refuse this host with the arguments, nil when it would run.
func (h FirewallHost) Refusal(ctx context.Context, action string, args ...string) error {
	plans := map[string]func([]string, []byte) (Plan, error){ActionFirewallOpen: h.planOpen, ActionFirewallClose: h.planClose,
		ActionFirewallEnable: h.planEnable, ActionFirewallContainers: h.planContainers, ActionFirewallReasonSet: h.planReason(true)}
	plan, err := plans[action](args, nil)
	if err != nil {
		return err
	}
	_, err = plan.Capture(ctx)
	return err
}

// Published are the ports that the rootful Docker engine publishes now, none when it does not run.
func (h FirewallHost) Published(ctx context.Context) []hostfirewall.OpenPort {
	ports, err := h.published(ctx, true)
	if err != nil {
		return nil
	}
	return ports
}

// VPNPort is the UDP port of the hub of the VPN of qhost on this host, 0 where this host is no hub. A configuration of
// that VPN without its state is an error, since its port is not known then.
func (h FirewallHost) VPNPort() (int, error) {
	data, err := fs.ReadFile(h.Env.FS, strings.TrimPrefix(vpnhub.StatePath, "/"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	st, err := vpnhub.ParseState(data)
	switch {
	case err != nil:
		return 0, err
	case st.Hub != nil:
		return st.Hub.Port, nil
	case st.Membership != nil:
		return 0, nil
	}
	if _, err := fs.Stat(h.Env.FS, strings.TrimPrefix(vpnhub.ConfigPath, "/")); !errors.Is(err, fs.ErrNotExist) {
		return 0, errors.New(vpnhub.ConfigPath + " is there, but " + vpnhub.StatePath + " names no VPN")
	}
	return 0, nil
}

// ListenPorts are the ports of SSH: those in the configuration of sshd, those a socket of systemd takes for it and the
// port of a move that waits for its confirmation. Any part that cannot be read makes it fail.
func (h SSHHost) ListenPorts(ctx context.Context) ([]int, error) {
	ports, err := h.sshdPorts(ctx)
	if err != nil {
		return nil, err
	}
	for _, socket := range []string{sshSocket, "sshd.socket"} {
		if out, _ := h.Env.Run(ctx, "systemctl", "is-active", socket); strings.TrimSpace(string(out)) != "active" {
			continue
		}
		listens, err := h.socketListens(ctx, socket)
		if err != nil {
			return nil, err
		}
		ports = append(ports, listenPorts(listens)...)
	}
	entries, err := h.Changes()
	if err != nil {
		return nil, err
	}
	if e, ok := PortTrial(entries); ok && len(e.Args) == 1 {
		if p, err := strconv.Atoi(e.Args[0]); err == nil {
			ports = append(ports, p)
		}
	}
	slices.Sort(ports)
	return slices.Compact(ports), nil
}
