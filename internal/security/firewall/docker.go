package firewall

import (
	"context"
	"io/fs"
	"net/netip"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// The firewall backends of Docker. DockerOff is Docker told not to touch the firewall.
const (
	DockerIptables = hostfirewall.DockerIptables
	DockerNftables = hostfirewall.DockerNftables
	DockerOff      = hostfirewall.DockerOff
)

// The states of the firewall for containers of qhost (Report.ContainerFirewall): ufw, or under firewalld the nftables
// table of qhost, decides also for the ports Docker publishes. Under ufw it is unknown without root, which alone reads
// the files of ufw. Under firewalld it is read without root: ContainersInactive is set up, but the table is not loaded
// since the start (the unit is not active), and ContainersForeign is a unit of that name that qhost did not write.
const (
	ContainersOn       = "on"
	ContainersOff      = "off"
	ContainersUnknown  = "unknown"
	ContainersInactive = "inactive"
	ContainersForeign  = "foreign"
)

// userChain is what the chain DOCKER-USER of one address family holds, the one place where rules apply to published
// ports with iptables.
type userChain struct {
	read bool
	// plain is set when the chain filters nothing, so it lets every published port through.
	plain bool
	hostfirewall.DockerUserChain
}

// dockerUser are the chains of both address families; a v6 chain that was not read leaves IPv6 to the v4 chain.
type dockerUser struct{ v4, v6 userChain }

func (d dockerUser) of(addr netip.Addr) userChain {
	if addr.Is6() && !addr.Is4In6() && d.v6.read {
		return d.v6
	}
	return d.v4
}

func readDockerUser(ctx context.Context, env Env, backend string) dockerUser {
	if backend != DockerIptables || !env.Root() || env.Run == nil {
		return dockerUser{}
	}
	return dockerUser{v4: readUserChain(ctx, env, "iptables"), v6: readUserChain(ctx, env, "ip6tables")}
}

func readUserChain(ctx context.Context, env Env, program string) userChain {
	out, err := env.Run(ctx, program, "-S", "DOCKER-USER")
	if err != nil {
		return userChain{}
	}
	c := hostfirewall.ParseDockerUser(string(out))
	return userChain{read: true, plain: !c.QHost && len(c.Foreign) == 0, DockerUserChain: c}
}

// containerFirewall tells whether the firewall for containers is on: the block of qhost is in the file of ufw and ufw
// leads the firewall, or under firewalld the unit of qhost is set up and loaded its table. It is empty without Docker.
func containerFirewall(ctx context.Context, env Env, kind Kind, docker string) string {
	if docker == "" {
		return ""
	}
	if kind == KindFirewalld {
		return firewalldContainers(ctx, env)
	}
	data, err := fs.ReadFile(env.FS, "etc/ufw/after.rules")
	switch {
	case err != nil && !env.Root():
		return ContainersUnknown
	case err == nil && kind == KindUFW && hostfirewall.HasContainerBlock(data):
		return ContainersOn
	}
	return ContainersOff
}

// containerReach judges a published port. Docker publishes it in front of the input rules of the firewall, so
// they do not decide it; only DOCKER-USER can, and with the block of qhost there it follows the ports ufw allows.
func containerReach(p Port, kind Kind, backend string, users dockerUser, table releasedPorts) (Reach, string) {
	addr, _ := netip.ParseAddr(p.Address)
	if addr.IsLoopback() {
		return ReachLocal, "published on the host itself only"
	}
	if kind == KindFirewalld && backend != DockerOff {
		return table.reach(p)
	}
	user := users.of(addr)
	own := user.QHost && len(user.Foreign) == 0
	switch {
	case backend == DockerOff:
		return ReachUnknown, "Docker is set not to change the firewall rules"
	case backend == DockerNftables:
		return ReachUnknown, "Docker publishes it with nftables rules that qhost does not assess yet"
	case !user.read:
		return ReachUnknown, "the chain DOCKER-USER, which can filter published ports, was not read"
	case user.plain:
		return ReachOpen, "Docker publishes it in front of the input rules, and DOCKER-USER filters nothing"
	case own && user.Allows(p.Protocol, p.Port):
		return ReachOpen, "ufw allows the port, and the firewall for containers lets it through"
	case own:
		return ReachBlocked, "the firewall for containers blocks it until ufw allows the port"
	}
	return ReachUnknown, "DOCKER-USER holds rules that qhost does not assess yet"
}
