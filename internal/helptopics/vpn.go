package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(86, helptopics.Topic{Name: "vpn-hub", Short: "Your own WireGuard network: its hub, and how your hosts join it as members", Text: vpnShort, Full: vpnTopic})
}

const vpnShort = `The VPN connects your own hosts and devices through a WireGuard network that only you run, with no third party. One host is the hub that the others connect to. It is reachable by a DNS name, so a move of the hub to another host does not touch the devices.

- qhost vpn hub setup <dns-name> makes this host the hub. It installs WireGuard if it is missing, makes the key of the hub on this host, opens the port in ufw and starts the interface qhost0. Nothing changes on a host until you run it.
- qhost vpn hub show reads the state without root. qhost vpn hub remove takes the hub away.
- Your other hosts join with a single-use invitation: qhost vpn members invite <name> on the hub, qhost vpn join <invitation> on the new host, qhost vpn members accept <answer> on the hub.
- Your devices, such as a phone, get their configuration on the hub: qhost vpn devices add <name> shows it once as a QR code for the WireGuard app.
- The DNS name must already point to this host; qhost sets no DNS record. Only ufw is supported as the firewall.
- In the terminal interface the main item Network has the tab VPN with the same.

Example:
- sudo qhost vpn hub setup vpn.example.org
- sudo qhost vpn members invite web-1

The complete text is in the manual: man qhost.`

const vpnTopic = `Your own VPN has one hub and any number of members. The members reach each other through the hub. The hub is a host with a fixed DNS name: when the hub moves to another host, only the DNS record changes and the devices keep their configuration. Use a name, not an IP address.

qhost vpn hub setup <dns-name> [--network <cidr>] [--port <port>] makes this host the hub. The network defaults to 10.99.0.0/24 and must be a private IPv4 network from /16 to /29 that does not overlap a route of this host. The port defaults to 51820 (udp). If WireGuard is not installed, the recipe wireguard (the package wireguard-tools) is installed first, as a change of its own with its own sentence and commands. Without --confirm every step shows its sentence and commands and nothing changes (exit code 2).

What the setup does as root: it makes the private key of the hub with wg genkey and keeps it only in /etc/wireguard/qhost0.conf (root only, mode 0600); no output, journal, log, proposal or state file holds it. It turns on forwarding of IPv4 in /etc/sysctl.d/90-qhost-vpn.conf so that members reach each other. It adds one ufw route rule that forwards only inside the VPN network; the forwarding policy and the rule files of ufw stay as they are. It opens the port in ufw with the reason WireGuard, starts wg-quick@qhost0 now and at every boot, and writes /etc/qhost/vpn.json (format number, DNS name, network, address, port, interface; no key). The hub has the first address of the network. qhost changes the firewall only where ufw leads it and refuses otherwise.

qhost vpn hub show reads /etc/qhost/vpn.json and whether the interface exists and the unit is active. It needs no root for an administrator of the group qhost; --output json gives the fields hub, dns_name, network, address, port, interface, interface_up, unit_active and running.

qhost vpn hub remove stops and turns off the interface, deletes the ufw rule and closes the port (a rule you removed by hand is skipped, no other rule is touched), and deletes the sysctl file, the configuration with the private key and the state file. Forwarding stays on and WireGuard stays installed. Members can no longer connect, and a new hub makes a new key that every member has to learn. It cannot be undone.

Setup and remove are the actions vpn.hub-setup and vpn.hub-remove of qhost host apply; qhost help host-admin lists them. 'sudo qhost host undo' takes a setup back. An agent may propose vpn.hub-setup; the key is never part of a proposal. vpn.hub-remove is decided by a person alone.

Your own hosts join the hub as members in three steps, each a change as root with its sentence and commands. No private key ever leaves the host that made it, and none is in an invitation, an answer, the state file, the journal or a log.

1. On the hub, qhost vpn members invite <name> gives the new host the next free address of the network and records a single-use invitation, valid for 24 hours, in /etc/qhost/vpn.json together with the public key of the hub, which qhost derives from its private key. The output shows the invitation, one line: qhost-vpn-invitation-v1:<id>:<dns-name>:<port>:<public key of the hub>:<address/length>:<expiry, UTC as YYYYMMDDHHMMSSZ>.
2. On the new host, qhost vpn join <invitation> installs the recipe wireguard if it is missing, makes the private key of this host with wg genkey and keeps it only in /etc/wireguard/qhost0.conf (root only). The configuration gives the host its address and the hub as its only peer, at the DNS name and port of the invitation, for the whole network, with a keepalive of 25 seconds. It starts wg-quick@qhost0 now and at every boot and records the membership in /etc/qhost/vpn.json. The output shows the answer, one line: qhost-vpn-answer-v1:<id>:<public key of this host>. qhost vpn answer shows it again.
3. On the hub, qhost vpn members accept <answer> adds the host as a peer with its address to /etc/wireguard/qhost0.conf, for every start, and with wg set to the running interface at once, and records it as a member. The invitation is used up with it.

Both texts are checked field by field before anything is written: an invitation or answer that is not exactly in this form, a key that is not 32 bytes in base64, an address outside the network or a DNS name that is not valid is refused. An invitation that expired is refused on both hosts; an answer to an invitation that was used or removed is refused on the hub. A host that already is a hub or a member cannot join.

qhost vpn members list shows the members with name, address, public key, when they joined and their last contact, the latest handshake of WireGuard, which only root reads (with sudo; otherwise needs-root), and the open invitations with their expiry. qhost vpn members remove <name> takes a member off the running interface and out of the configuration and the state file, or takes back an open invitation. The configuration on the removed host stays there; 'sudo qhost host undo' takes back a join on that host.

These are the actions vpn.member-invite, vpn.member-add, vpn.member-remove and vpn.join; 'sudo qhost host undo' takes each of them back. None can be proposed: who may reach your hosts through the VPN is decided by a person.

Your own devices, such as a phone or a laptop, join on the hub alone: qhost vpn devices add <name> [--key <public-key>] [--internet --dns <ip>] [--file <path>] gives the device the next free address and adds it as a peer to /etc/wireguard/qhost0.conf, reloads wg-quick@qhost0 so that the running interface takes it without cutting the other members off, and records it as a member of the kind device in /etc/qhost/vpn.json. Its configuration has the hub as its only peer at the DNS name and port of the hub, with a keepalive of 25 seconds.

- Without --key qhost makes the key pair of the device on the hub with wg genkey and shows the configuration once: as a QR code for the WireGuard app and as text, and with --file also in a new file that belongs to the admin behind sudo, mode 0600, never over an existing file. Then the private key is gone from the host: no journal, log, state file, argument or proposal holds it, and an agent cannot run the command. Delete the file once the device has the configuration. A lost configuration means removing the device and adding it again. With --output json the field config holds it.
- With --key the WireGuard app of the device made the key pair and shows the public key; qhost checks that it is a WireGuard key and adds only that. The configuration it shows has a comment in place of the private key; fill its values into the tunnel of the app.
- By default the device sends only the traffic for the network of the VPN through the hub. With --internet it sends all its traffic through the hub (AllowedIPs 0.0.0.0/0) and asks the DNS server that --dns names, an IP address; there is no preset provider. The hub then forwards the internet traffic of such devices and translates their addresses (NAT), so they appear on the internet with the address of the hub. The first such device adds a ufw route rule from qhost0 to the outside for the network of the VPN with the comment "WireGuard VPN internet" (the before.rules of ufw stay as they are), the rule iptables -t nat -A POSTROUTING -s <network> ! -o qhost0 -j MASQUERADE at once, and PostUp and PreDown lines in /etc/wireguard/qhost0.conf that add and delete it with every start and stop of the interface. ufw needs iptables, so it is there on every hub. Removing the last such device, undoing the first or removing the hub takes all of it away again. The VPN carries IPv4 only, so the hub forwards no IPv6 for the devices.

qhost vpn members list shows the devices with the kind device, and qhost vpn devices remove <name> takes a device out like a member. The action is vpn.device-add; 'sudo qhost host undo' takes it back. It cannot be proposed: it makes a private key that only the person at the terminal may see.

The members reach each other through the hub. The firewall of a member stays as it is, so a service on a member is reachable over the VPN only where its firewall lets it through. The VPN is for your own hosts and devices. SSH from outside stays open as it is.`
