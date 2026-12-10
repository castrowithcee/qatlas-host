package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(86, helptopics.Topic{Name: "vpn-hub", Short: "Your own WireGuard network: making this host its hub, showing it, removing it", Text: vpnShort, Full: vpnTopic})
}

const vpnShort = `The VPN connects your own hosts and devices through a WireGuard network that only you run, with no third party. One host is the hub that the others connect to. It is reachable by a DNS name, so a move of the hub to another host does not touch the devices.

- qhost vpn hub setup <dns-name> makes this host the hub. It installs WireGuard if it is missing, makes the key of the hub on this host, opens the port in ufw and starts the interface qhost0. Nothing changes on a host until you run it.
- qhost vpn hub show reads the state without root. qhost vpn hub remove takes the hub away.
- The DNS name must already point to this host; qhost sets no DNS record. Only ufw is supported as the firewall.
- In the terminal interface the main item Network has the tab VPN with the same.

Example:
- sudo qhost vpn hub setup vpn.example.org

The complete text is in the manual: man qhost.`

const vpnTopic = `Your own VPN has one hub and any number of members. The members reach each other through the hub. The hub is a host with a fixed DNS name: when the hub moves to another host, only the DNS record changes and the devices keep their configuration. Use a name, not an IP address.

qhost vpn hub setup <dns-name> [--network <cidr>] [--port <port>] makes this host the hub. The network defaults to 10.99.0.0/24 and must be a private IPv4 network from /16 to /29 that does not overlap a route of this host. The port defaults to 51820 (udp). If WireGuard is not installed, the recipe wireguard (the package wireguard-tools) is installed first, as a change of its own with its own sentence and commands. Without --confirm every step shows its sentence and commands and nothing changes (exit code 2).

What the setup does as root: it makes the private key of the hub with wg genkey and keeps it only in /etc/wireguard/qhost0.conf (root only, mode 0600); no output, journal, log, proposal or state file holds it. It turns on forwarding of IPv4 in /etc/sysctl.d/90-qhost-vpn.conf so that members reach each other. It adds one ufw route rule that forwards only inside the VPN network; the forwarding policy and the rule files of ufw stay as they are. It opens the port in ufw with the reason WireGuard, starts wg-quick@qhost0 now and at every boot, and writes /etc/qhost/vpn.json (format number, DNS name, network, address, port, interface; no key). The hub has the first address of the network. qhost changes the firewall only where ufw leads it and refuses otherwise.

qhost vpn hub show reads /etc/qhost/vpn.json and whether the interface exists and the unit is active. It needs no root for an administrator of the group qhost; --output json gives the fields hub, dns_name, network, address, port, interface, interface_up, unit_active and running.

qhost vpn hub remove stops and turns off the interface, deletes the ufw rule and closes the port (a rule you removed by hand is skipped, no other rule is touched), and deletes the sysctl file, the configuration with the private key and the state file. Forwarding stays on and WireGuard stays installed. Members can no longer connect, and a new hub makes a new key that every member has to learn. It cannot be undone.

Setup and remove are the actions vpn.hub-setup and vpn.hub-remove of qhost host apply; qhost help host-admin lists them. 'sudo qhost host undo' takes a setup back. An agent may propose vpn.hub-setup; the key is never part of a proposal. vpn.hub-remove is decided by a person alone.

The VPN is for your own hosts and devices. SSH from outside stays open as it is. Members and devices are not part of this yet.`
