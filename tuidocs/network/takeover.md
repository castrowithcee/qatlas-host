---
title: VPNs found on this host
order: 15
keywords: [network, vpn, wireguard, take over, found, detect, hub, member, peer, last contact, headscale, netbird, tailscale, sudo, private key]
screens: ["title:title.vpntakeover"]
---
# VPNs found on this host

The page VPN looks for VPNs that Qatlas Host does not lead and lists them in the panel **Found on this host**. Looking changes nothing, and a private key is never read, shown or logged. NetBird and Tailscale have their own panels; the panel here adds Headscale, which Qatlas Host only shows.

For each WireGuard it shows the interface, whether it is up, its role (hub, member or other), the port, the addresses and each peer with its public key, allowed addresses, endpoint and last contact. The configurations in `/etc/wireguard/` and the peers can only be read by root: without root the panel shows the interfaces with their addresses and says that sudo shows more, so start Qatlas Host with `sudo`.

Under each WireGuard the panel says whether Qatlas Host can take it over, or why not. It fits the model of Qatlas Host when it is a hub on the first address of a private IPv4 network with peers of single addresses, or a member with the hub at a DNS name as its only peer. A host that has a hub or a membership of Qatlas Host takes nothing over.

{vpntakeover} (take over WireGuard) asks for it. A member is asked at once. For a hub, and where several fit, a form asks which one and the DNS name the members reach the hub by (required for a hub, it must point to this host, and a member takes none); each wrong entry is refused at its field. The question shows every command, and only `y` runs it with sudo.

The configuration keeps its key, address, port and peers and moves to `/etc/wireguard/qhost0.conf`. The old service stops and `wg-quick@qhost0` starts, so the VPN is down for a moment. A hub gets forwarding, the firewall rule inside the network and the open port as a new hub does, and its peers become members named after their address. A member then shows **Member of a WireGuard network** without an answer: it has no invitation, and the hub knows it already. The journal (Host, Changes) or `sudo qhost host undo` puts the old name and service back.

The same on the command line: `qhost vpn detect` and `sudo qhost vpn take-over`; see `qhost help vpn-hub`.
