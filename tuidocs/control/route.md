---
title: Way to the host
order: 35
keywords: [qrelay, way, route, relay, direct, address, behind NAT, private address, relay only, host key]
screens: ["title:title.ctlroute"]
---
# Way to the host

A coupled host is reached directly at its address and SSH port, over qrelay, or both. qrelay is a tool that connects machines that cannot reach each other, such as a host behind a home router or with SSH closed to the internet. Its client must run on this host and on the other one, and the owner of the other host shares its SSH server in qrelay.

{ctlroute} on the marked host, or in the view of a host, asks for the changes and shows the exact command, `sudo qhost control route set` or `sudo qhost control route clear`. Nothing is sent to the host. The way over qrelay is a person, a machine and a service as `qrelay right list` shows them, usually ssh.

- With both ways the direct one is tried first, for 5 seconds. Only when no connection or SSH login comes about does this host take qrelay. A direct way that failed is left out for 10 minutes.
- A wrong host key ends the connection on either way and never leads to the other one. A change that was already sent is never sent again over the other way, its result stays unclear.
- Only over qrelay is needed when the address in the token leads to another computer from here, for example a private address that another machine has in your own network. Otherwise that machine answers first with a wrong host key, and the connection ends there. With it, no direct address is kept.
- Take qrelay away leaves the direct way. It is refused for a host without a direct address.

The list shows the way used last in the column Way, and the view of a host in the panel Pairing. If qrelay does not connect, the cause names the next step. If an address is set, both ways failed. When the host service runs as the user `qhost`, that user needs the group qrelay-users and a right from `sudo qrelay right assign`, and the service must be restarted once.

Details: `qhost control route --help`, `qhost control redeem --help`.
