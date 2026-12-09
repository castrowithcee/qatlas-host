---
title: Network
order: 9
keywords: [network, tailscale, netbird, headscale, vpn, setup key, management server, sign-in, auth key, approval, address]
screens: [network]
---
# Network

Shows how Tailscale and NetBird are doing on this host, one panel for each. The area appears as soon as one of them is there, and it only reads: it changes nothing and starts nothing. It reads Tailscale the way `tailscale status` does for any user, so it needs no root, and it reads again every few seconds and with {reload}.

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
