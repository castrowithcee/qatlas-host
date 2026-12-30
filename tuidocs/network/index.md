---
title: Network
order: 9
keywords: [network, addresses, vpn, wireguard, hub, member, invitation, answer, join, dns name, tailscale, netbird, headscale, vpn, setup key, management server, sign-in, auth key, approval, address]
screens: [network, network/network, title:title.vpnsetup, title:title.vpninvite, title:title.vpnaccept, title:title.vpnmemberremove, title:title.vpncopy, title:title.vpnjoin]
---
# Network

The page VPN shows your own WireGuard network and the VPN clients of this host: first the hub, then one panel each for Tailscale and NetBird where they are there, then the panel of the VPNs found that Qatlas Host does not lead (help page VPNs found on this host). The page Addresses shows the interfaces, addresses and domains of this host and checks them. The area is always shown, since the hub is set up here and the addresses of a host are always there to see. Reading changes nothing and needs no root; the page reads again every few seconds and with {reload}.

## Your own VPN (WireGuard hub)

A hub is the host that your other hosts and devices connect to; through it they reach each other. It has a DNS name, so a move of the hub to another host does not touch the devices. Nothing changes on a host until you set the hub up.

Without a hub the panel says **not set up** and explains what setting up does. {new} opens the form: the DNS name of the hub (required, for example `vpn.example.org`, it must already point to this host: Qatlas Host sets no DNS record), the network (default `10.99.0.0/24`, a private network from /16 to /29 that this host does not use yet) and the port (default 51820, UDP). Each wrong entry is refused at its field. Then you see the question with every command, and only `y` runs it with sudo. If WireGuard is missing, one question covers both steps: installing `wireguard-tools` first, then setting up the hub.

Behind the question, Qatlas Host makes the private key of the hub on this host and keeps it only in `/etc/wireguard/qhost0.conf`, readable by root only. It is never shown or logged and is not part of a proposal. Qatlas Host turns on forwarding of IPv4, adds one ufw rule or the firewalld policy `qhost-vpn` that forwards traffic only inside the VPN network, opens the port with the reason WireGuard, starts the interface `qhost0` now and at every boot, and writes `/etc/qhost/vpn.json` without any key. It changes the firewall only where ufw or firewalld leads it and refuses otherwise. firewalld reloads for the policy: open connections stay, and Docker writes its rules again. The journal can undo the setup.

With a hub the panel shows the DNS name, network, the address of the hub, the port and whether the interface `qhost0` exists. If the interface is not up, the panel says so: Host > Services shows the log of the service `wg-quick@qhost0` and restarts it. {delete} removes the hub after a question: it stops the interface, deletes the firewall rule, closes the port and deletes the configuration with the private key. That cannot be undone, and a new hub makes a new key that every member has to learn. Forwarding stays on and WireGuard stays installed.

To move the hub to another host without touching a single member or device, see the help page Moving the hub to another host: {vpnmove} (move hub) makes a package that a password opens, and {vpnimport} (import hub package) sets up the new hub from it. The same on the command line: `qhost vpn hub setup|show|remove|export|import|dns`; see `qhost help vpn-hub`.

## Hosts that join your VPN

A host joins in three steps. Nothing travels between the hosts by itself: you copy two short texts from one screen to the other. Neither holds a private key; the private key of a host is made on that host and never leaves it.

On the hub the panel **Members** lists the members and the open invitations. For a member it shows the name, the address, the day it joined and the last contact. The last contact is the latest handshake of WireGuard, and only root can read it: without root the panel says **not available** and that sudo shows it, so start Qatlas Host with `sudo` to see it.

1. On the hub, {new} (invite host) asks for a name for the new host, such as `web-1`. After the question, Qatlas Host reserves the next free address of the network and records an invitation that is valid for 24 hours and works once. The panel shows the invitation as one line of text, `qhost-vpn-invitation-v1:...`, with the address, the public key of the hub and its DNS name with the port. {copy} (copy invitation) puts it on the clipboard through the terminal; with several open invitations it asks which. Take it to the new host.
2. On the new host, which has no hub of its own, {vpnjoin} (join hub) asks for the invitation. The text is checked at its field; a text that is not an invitation of Qatlas Host, or one that expired, is refused. In the question you see every command. Behind it Qatlas Host installs `wireguard-tools` if it is missing, makes the private key of this host and keeps it only in `/etc/wireguard/qhost0.conf` (root only, never shown), writes the interface `qhost0` with the hub as its only peer and starts it now and at every boot. The panel then shows **Member of a WireGuard network** with the hub, the address of this host and the answer, one line `qhost-vpn-answer-v1:...` with the public key of this host. {copy} (copy answer) puts it on the clipboard, and the panel shows it again whenever you come back.
3. On the hub, {vpnaccept} (paste answer) takes the answer. The question names the host that belongs to it and shows the commands: the host is added with its public key as a peer to the interface and to the configuration and recorded as a member. An answer to an invitation that expired, was used or was removed is refused. The hosts of the network then reach each other through the hub.

{vpnmemberremove} (remove member) asks which member or open invitation to remove. A member is taken off the interface and out of the list, so it can no longer reach the hub or the others; its configuration on its own host stays. An open invitation is withdrawn, so its answer is refused. Every one of these changes can be taken back with the journal (Host, Changes) or `sudo qhost host undo`.

A member has no key to leave: take its join back in the journal or with `sudo qhost host undo`, and remove the host on the hub as well. The recipe `wireguard` stays installed.

The same on the command line: `qhost vpn members invite|accept|list|remove`, `qhost vpn join` and `qhost vpn answer`; see `qhost help vpn-hub`. Your own phones, tablets and laptops join as devices: see the help page Devices of your VPN.

## Tailscale

The panel says in a sentence what the state means and what to do:

- **connected**: the host is part of its network. Name, network and addresses are shown.
- **not signed in**: the client runs, but the host has not joined a network. Set it up under Software > Recipes with an auth key from the admin of the network, or with `sudo qhost software configure tailscale --secrets-stdin`. The key is never shown or logged. For your own control server, such as Headscale, set its address as the setting `login-server` first.
- **waiting for approval**: the host has signed in, but the admin of the network has to approve it.
- **not running**: the background service `tailscaled` is not running.
- **switched off**: the client was switched off with `tailscale down`.
- **starting**: the client has not connected yet.
- **unknown state**: the client reports a state this version of Qatlas Host does not know.

The auth key is never shown here.

## NetBird

The recipe `netbird` (`sudo qhost software install netbird`) runs the NetBird client as a container, a stack of the deployment, on the network of the host, so that other hosts and devices can reach it directly. The setting `management-url` is the address of the management server: NetBird Cloud by default, or your own, https only. The client image is pinned to one version and its digest. NetBird needs no root to read: the panel looks at the network interface `wt0` that the client creates and at the state of Qatlas Host. It shows:

- **connected**: the host has addresses in the NetBird network. They are shown with the management server.
- **not connected**: Qatlas Host set the client up, but the host has no address yet. From the host Qatlas Host cannot see why. Usually the setup key is missing or was refused, the management server cannot be reached, or the container does not run. Give the key under Software > Recipes, or with `sudo qhost software configure netbird --secrets-stdin` and `{"setup-key":"..."}` on standard input. Deployment > Containers shows the log of the client.

The setup key is kept in the vault and in `secrets.env` of the stack, which Git never holds. It is never shown, logged or part of a proposal.

A NetBird that was already there is shown as it is and stays unchanged. The recipe does not install a second client beside a connected one.

If a state cannot be read for a moment, the page keeps the last values and says so.

{menu} and a name go to another area and {quit} leaves.

Details: `qhost help software`.
