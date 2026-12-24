package deploysetup

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/hookservice"
	"github.com/castrowithcee/qatlas-host/internal/traefikfilter"
)

// ProxySocketTmpfilesConf holds the rule of the folder of the socket for the proxy. It makes the folder at boot,
// before Docker would make one with its own mode for the mount, and stopping the service leaves it.
const ProxySocketTmpfilesConf = tmpfilesDir + "/qhost-traefik.conf"

// planProxySocket adds the steps for the folder of the socket for the proxy, which only the deploy service of the
// system engine has.
func (h Host) planProxySocket(ctx context.Context, plan *Plan, instance string) {
	if instance == hookservice.SystemInstance {
		h.addProxySocket(ctx, plan, func(string) string { return Service })
	}
}

func (h Host) addProxySocket(ctx context.Context, plan *Plan, unitOf func(string) string) {
	rule := []byte("d " + traefikfilter.Dir + " 0700 root root -\n")
	h.addFolderRule(ctx, plan, ProxySocketTmpfilesConf, rule, []string{traefikfilter.Dir}, unitOf)
}

// RefreshProxySocket makes the rule and the folder where an earlier release set up the deploy service of the
// system engine. It restarts nothing and touches no proxy.
func (h Host) RefreshProxySocket(ctx context.Context) error {
	if !Installed(h.Root) {
		return nil
	}
	var plan Plan
	h.addProxySocket(ctx, &plan, nil)
	return plan.Apply(ctx)
}
