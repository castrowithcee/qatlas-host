package vpnhub

import (
	"net/netip"
	"slices"
	"strings"
)

// The hub sends the internet traffic of its devices out and translates their addresses (NAT) only while a device has
// Internet, where ufw leads the firewall: one ufw route rule from the interface to the outside, limited to the network, and a MASQUERADE rule of
// iptables for traffic of the network that leaves through another interface. ufw needs iptables, so it is there on every
// such hub; ufw keeps its before.rules as they are. wg-quick adds the MASQUERADE rule with PostUp when the interface starts and
// deletes it with PreDown when it stops, and the change adds or deletes it at once on the running interface.
const (
	// InternetRouteComment is the comment of the ufw route rule for the internet traffic of the devices.
	InternetRouteComment = "WireGuard VPN internet"
)

// NATRule is the iptables rule (after the table and the verb) that translates the traffic of the network to the outside.
func NATRule(network netip.Prefix) []string {
	return []string{"POSTROUTING", "-s", network.Masked().String(), "!", "-o", Interface, "-j", "MASQUERADE"}
}

// NATArgv is the iptables command that adds (-A) or deletes (-D) the rule.
func NATArgv(network netip.Prefix, verb string) []string {
	return append([]string{"iptables", "-w", "-t", "nat", verb}, NATRule(network)...)
}

// natLines are the lines of the [Interface] section that keep the rule while the interface runs. PreDown passes over a
// rule that is gone already, so that stopping the interface never fails on it.
func natLines(network netip.Prefix) []string {
	return []string{"PostUp = " + strings.Join(NATArgv(network, "-A"), " "), "PreDown = " + strings.Join(NATArgv(network, "-D"), " ") + " || true"}
}

// SetNAT adds (on) or takes out the NAT lines of the network in the [Interface] section of the configuration of the hub;
// every other line stays.
func SetNAT(conf []byte, network netip.Prefix, on bool) []byte {
	ours := natLines(network)
	var out []string
	inInterface := false
	for _, line := range strings.Split(strings.TrimRight(string(conf), "\n"), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "[") {
			if inInterface && on {
				out = appendBeforeBlank(out, ours)
			}
			inInterface = strings.TrimSpace(line) == "[Interface]"
		}
		if !slices.Contains(ours, line) {
			out = append(out, line)
		}
	}
	if inInterface && on {
		out = appendBeforeBlank(out, ours)
	}
	return []byte(strings.Join(out, "\n") + "\n")
}

func appendBeforeBlank(out, lines []string) []string {
	end := len(out)
	for end > 0 && strings.TrimSpace(out[end-1]) == "" {
		end--
	}
	return append(append(append([]string{}, out[:end]...), lines...), out[end:]...)
}

// HasNAT says whether the configuration holds the NAT lines of the network.
func HasNAT(conf []byte, network netip.Prefix) bool {
	lines := strings.Split(string(conf), "\n")
	for _, l := range natLines(network) {
		if !slices.Contains(lines, l) {
			return false
		}
	}
	return true
}

// InternetDevices counts the devices that send all their traffic through the hub.
func (s State) InternetDevices() int {
	n := 0
	for _, m := range s.Members {
		if m.Internet {
			n++
		}
	}
	return n
}
