package firewall

import (
	"context"
	"io/fs"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// firewalldContainers tells the state of the firewall for containers under firewalld from what anyone can read: the
// unit qhost writes, whether systemd has it active and, with root, whether nft lists the table.
func firewalldContainers(ctx context.Context, env Env) string {
	data, err := fs.ReadFile(env.FS, strings.TrimPrefix(hostfirewall.ContainerUnitPath, "/"))
	switch {
	case err != nil:
		return ContainersOff
	case string(data) != hostfirewall.ContainerUnitContent:
		return ContainersForeign
	case !hostfirewall.ServiceActive(ctx, env, hostfirewall.ContainerUnit):
		return ContainersInactive
	case env.Root() && env.Run != nil:
		if out, err := env.Run(ctx, "nft", "list", "tables"); err == nil && !hostfirewall.ContainerTableLoaded(string(out)) {
			return ContainersInactive
		}
	}
	return ContainersOn
}

// releasedPorts is the firewall for containers under firewalld as far as it judges a published port: its state and,
// when it is on, the ports its file releases, which the group qhost may read.
type releasedPorts struct {
	state string
	ports []hostfirewall.OpenPort
	ok    bool
}

func (t *releasedPorts) read(env Env) {
	data, err := fs.ReadFile(env.FS, strings.TrimPrefix(hostfirewall.ContainerTableFile, "/"))
	if err != nil {
		return
	}
	t.ports, err = hostfirewall.ParseContainerTable(data)
	t.ok = err == nil
}

// reach judges a published port that is not on loopback. The table lets a new connection through only on a released
// port; where it is not on, Docker publishes the port past firewalld.
func (t releasedPorts) reach(p Port) (Reach, string) {
	switch {
	case t.state == ContainersOn && !t.ok:
		return ReachUnknown, "the list of ports that the firewall for containers releases cannot be read"
	case t.state == ContainersOn && slices.ContainsFunc(t.ports, func(o hostfirewall.OpenPort) bool { return o.Port == p.Port && o.Protocol == p.Protocol }):
		return ReachOpen, "firewalld opens the port, and the firewall for containers lets it through"
	case t.state == ContainersOn:
		return ReachBlocked, "the firewall for containers blocks it until firewalld opens the port"
	case t.state == ContainersForeign:
		return ReachUnknown, "a unit of the firewall for containers exists that qhost did not write"
	case t.state == ContainersInactive:
		return ReachOpen, "the table of the firewall for containers is not loaded, so Docker publishes it past firewalld"
	}
	return ReachOpen, "Docker publishes it past firewalld, and the firewall for containers of qhost is not set up"
}
