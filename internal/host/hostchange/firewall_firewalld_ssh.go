package hostchange

import (
	"context"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// firewalldSSH is the service that opens the port of SSH in the zones firewalld comes with, so a zone lists no port for
// it. It is the one service qhost removes, and only after SSH moved to another port.
const firewalldSSH = "ssh"

// firewalldServices reads the services of the zone in the running firewall and in the permanent configuration.
func (h FirewallHost) firewalldServices(ctx context.Context, zone string) (map[string][]string, error) {
	out := map[string][]string{}
	for _, l := range []string{layerRuntime, layerPermanent} {
		services, err := hostfirewall.FirewalldServices(ctx, h.Env, zone, l == layerPermanent)
		if err != nil {
			return nil, err
		}
		out[l] = services
	}
	return out, nil
}

// zoneEntries are what the change is compared with: the services of the zone where it removes or adds the service of SSH,
// else its ports. It refuses a port that a range of the zone holds.
func (c *firewallChange) zoneEntries(ctx context.Context, ports map[string][]string, undo bool) (map[string][]string, error) {
	if err := c.refuseRange(ports); err != nil {
		return nil, err
	}
	switch {
	case !undo && !c.open && len(c.layersToChange(ports, false)) == 0:
		return c.sshServiceToClose(ctx)
	case c.st.Service == "":
		return ports, nil
	}
	services, err := c.h.firewalldServices(ctx, c.st.Zone)
	if err != nil {
		return nil, Refusef("the rules of the firewall cannot be read: %v", err)
	}
	return services, nil
}

// sshServiceToClose lets the change remove the service ssh when the port, which no configuration lists, is the one
// port that service opens. It returns what the change then looks at, none for any other port.
func (c *firewallChange) sshServiceToClose(ctx context.Context) (map[string][]string, error) {
	if c.st.Protocol != "tcp" {
		return nil, nil
	}
	ports, err := hostfirewall.FirewalldServicePorts(ctx, c.h.Env, firewalldSSH)
	if err != nil || !slices.Equal(ports, []string{strconv.Itoa(c.st.Port) + "/tcp"}) {
		return nil, nil
	}
	services, err := c.h.firewalldServices(ctx, c.st.Zone)
	if err != nil {
		return nil, Refusef("the rules of the firewall cannot be read: %v", err)
	}
	c.st.Service = firewalldSSH
	return services, nil
}

// validClosedService says the recorded change names no service, or the one it may remove for a TCP port.
func validClosedService(st firewallState) bool {
	return st.Service == "" || st.Service == firewalldSSH && st.Protocol == "tcp"
}
