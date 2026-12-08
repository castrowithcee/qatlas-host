---
title: Network
order: 9
keywords: [network, tailscale, headscale, vpn, sign-in, auth key, approval, address]
screens: [network]
---
# Network

Shows how Tailscale is doing on this host. The area appears only when the Tailscale client is installed, and it only reads: it changes nothing and starts nothing. It reads the client the way `tailscale status` does for any user, so it needs no root, and it reads again every few seconds and with {reload}.

The panel names the state and says in a sentence what it means and what to do:

- **connected**: the host is part of its network. Name, network and addresses are shown.
- **not signed in**: the client runs, but the host has not joined a network. Sign it in with `sudo qhost software configure tailscale --secrets-stdin` and an auth key from the admin of the network. For your own control server, such as Headscale, set its address as the setting `login-server` first.
- **waiting for approval**: the host has signed in, but the admin of the network has to approve it.
- **not running**: the background service `tailscaled` is not running.
- **switched off**: the client was switched off with `tailscale down`.
- **starting**: the client has not connected yet.
- **unknown state**: the client reports a state this version of qhost does not know.

The auth key is never shown here. If the state cannot be read for a moment, the page keeps the last values and says so.

{menu} switches to another area and {quit} leaves.

Details: `qhost help software`.
