---
title: Network
order: 9
keywords: [network, addresses, vpn, wireguard, hub, dns name, tailscale, netbird, headscale, vpn, setup key, management server, sign-in, auth key, approval, address]
screens: [network, network/network, title:title.vpnsetup]
---
# Network

The tab VPN shows your own WireGuard network and the VPN clients of this host: first the hub, then one panel each for Tailscale and NetBird where they are there. The tab Addresses shows the interfaces, addresses and domains of this host and checks them. The area is always shown, since the hub is set up here and the addresses of a host are always there to see. Reading changes nothing and needs no root; the page reads again every few seconds and with {reload}.

## Your own VPN (WireGuard hub)

A hub is the host that your other hosts and devices connect to; through it they reach each other. It has a DNS name, so a move of the hub to another host does not touch the devices. Nothing changes on a host until you set the hub up.

Without a hub the panel says **not set up** and explains what setting up does. {new} opens the form: the DNS name of the hub (required, for example `vpn.example.org`, it must already point to this host: qhost sets no DNS record), the network (default `10.99.0.0/24`, a private network from /16 to /29 that this host does not use yet) and the port (default 51820, UDP). Each wrong entry is refused at its field. Then you see the question with every command, and only `y` runs it with sudo. If WireGuard is missing, one question covers both steps: installing `wireguard-tools` first, then setting up the hub.

Behind the question, qhost makes the private key of the hub on this host and keeps it only in `/etc/wireguard/qhost0.conf`, readable by root only. It is never shown or logged and is not part of a proposal. qhost turns on forwarding of IPv4, adds one ufw rule that forwards traffic only inside the VPN network, opens the port in ufw with the reason WireGuard, starts the interface `qhost0` now and at every boot, and writes `/etc/qhost/vpn.json` without any key. It changes the firewall only where ufw leads it and refuses otherwise. The journal can undo the setup.

With a hub the panel shows **running** or **not running**, the DNS name, network, the address of the hub, the port and whether the interface `qhost0` exists. **not running** means the interface is not up: look at `sudo systemctl status wg-quick@qhost0`. {delete} removes the hub after a question: it stops the interface, deletes the ufw rule, closes the port and deletes the configuration with the private key. That cannot be undone, and a new hub makes a new key that every member has to learn. Forwarding stays on and WireGuard stays installed.

The same on the command line: `qhost vpn hub setup|show|remove`; see `qhost help vpn-hub`.

## Tailscale

The panel names the state and says in a sentence what it means and what to do:

- **connected**: the host is part of its network. Name, network and addresses are shown.
- **not signed in**: the client runs, but the host has not joined a network. Sign it in with `sudo qhost software configure tailscale --secrets-stdin` and an auth key from the admin of the network. For your own control server, such as Headscale, set its address as the setting `login-server` first.
- **waiting for approval**: the host has signed in, but the admin of the network has to approve it.
- **not running**: the background service `tailscaled` is not running.
- **switched off**: the client was switched off with `tailscale down`.
- **starting**: the client has not connected yet.
- **unknown state**: the client reports a state this version of qhost does not know.

The auth key is never shown here.

## NetBird

The recipe `netbird` (`sudo qhost software install netbird`) runs the NetBird client as a container, a stack of the deployment, on the network of the host, so that other hosts and devices can reach it directly. The setting `management-url` is the address of the management server: NetBird Cloud by default, or your own, https only. The client image is pinned to one version and its digest. NetBird needs no root to read: the panel looks at the network interface `wt0` that the client creates and at the state of qhost. It shows:

- **connected**: the host has addresses in the NetBird network. They are shown with the management server.
- **not connected**: qhost set the client up, but the host has no address yet. From the host qhost cannot see why. Usually the setup key is missing or was refused, the management server cannot be reached, or the container does not run. Give the key with `sudo qhost software configure netbird --secrets-stdin` and `{"setup-key":"..."}` on standard input, and read the client's log with `sudo docker logs netbird-netbird-1`.

The setup key is kept in the vault and in `secrets.env` of the stack, which Git never holds. It is never shown, logged or part of a proposal.

A NetBird that was already there is shown as it is and stays unchanged. The recipe does not install a second client beside a connected one.

If a state cannot be read for a moment, the page keeps the last values and says so.

{menu} switches to another area and {quit} leaves.

Details: `qhost help software`.
