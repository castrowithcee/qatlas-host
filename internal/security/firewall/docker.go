package firewall

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/netip"
	"strings"
)

// The firewall backends of Docker. DockerOff is Docker told not to touch the firewall.
const (
	DockerIptables = "iptables"
	DockerNftables = "nftables"
	DockerOff      = "off"
)

// dockerBackend tells how Docker sets up the rules for the ports it publishes, from its daemon configuration; it
// is empty when Docker is not installed. Docker uses iptables unless firewall-backend names nftables.
func dockerBackend(fsys fs.FS) string {
	if !exists(fsys, "etc/docker") && !exists(fsys, "run/docker.sock") && !packageInstalled(fsys, "docker-ce") && !packageInstalled(fsys, "docker.io") {
		return ""
	}
	var cfg struct {
		Iptables *bool  `json:"iptables"`
		Backend  string `json:"firewall-backend"`
	}
	if data, err := fs.ReadFile(fsys, "etc/docker/daemon.json"); err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	switch {
	case cfg.Iptables != nil && !*cfg.Iptables:
		return DockerOff
	case cfg.Backend == DockerNftables:
		return DockerNftables
	}
	return DockerIptables
}

// userChain is what the chain DOCKER-USER holds, the one place where rules apply to published ports with iptables.
type userChain struct {
	read bool
	// plain is set when the chain holds nothing but RETURN, so it filters no published port.
	plain bool
}

func readDockerUser(ctx context.Context, env Env, backend string) userChain {
	if backend != DockerIptables || !env.root() || env.Run == nil {
		return userChain{}
	}
	out, err := env.Run(ctx, "iptables", "-S", "DOCKER-USER")
	if err != nil {
		return userChain{}
	}
	u := userChain{read: true, plain: true}
	for _, line := range trimLines(out) {
		if strings.HasPrefix(line, "-A DOCKER-USER") && !strings.HasSuffix(line, "-j RETURN") {
			u.plain = false
		}
	}
	return u
}

// containerReach judges a published port. Docker publishes it in front of the input rules of the firewall, so
// they do not decide it; only DOCKER-USER can.
func containerReach(p Port, backend string, user userChain) (Reach, string) {
	if addr, _ := netip.ParseAddr(p.Address); addr.IsLoopback() {
		return ReachLocal, "published on the host itself only"
	}
	switch {
	case backend == DockerOff:
		return ReachUnknown, "Docker is set not to change the firewall rules"
	case backend == DockerNftables:
		return ReachUnknown, "Docker publishes it with nftables rules that qhost does not assess yet"
	case !user.read:
		return ReachUnknown, "the chain DOCKER-USER, which can filter published ports, was not read"
	case user.plain:
		return ReachOpen, "Docker publishes it in front of the input rules, and DOCKER-USER filters nothing"
	}
	return ReachUnknown, "DOCKER-USER holds rules that qhost does not assess yet"
}
