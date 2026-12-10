package routes

import (
	"fmt"
	"net/netip"
)

// ProxySubnet is the subnet of the default network of the proxy stack. The recipe fixes it in the compose file, so it
// stays the same when the network is made again and the firewall rule for it stays right. It is a private range that
// Docker's own pools (172.16/12, 192.168/16) and the usual home and cloud networks seldom use; a host that uses it
// already is refused with a clear message before anything is opened.
const ProxySubnet = "10.213.42.0/24"

// GatewayOf returns the first address of subnet, which Docker gives the bridge of a network: the host, as a container
// of that network reaches it.
func GatewayOf(subnet string) (string, error) {
	p, err := netip.ParsePrefix(subnet)
	if err != nil || !p.Addr().Is4() || p.Bits() > 30 {
		return "", fmt.Errorf("%q is not an IPv4 subnet with room for a gateway", subnet)
	}
	return p.Masked().Addr().Next().String(), nil
}

// ProxyGateway is the Gateway of the proxy network of the recipe.
func ProxyGateway() (string, error) { return GatewayOf(ProxySubnet) }
