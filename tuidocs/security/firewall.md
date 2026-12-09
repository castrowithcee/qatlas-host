---
title: Firewall
order: 12
keywords: [firewall, ports, ufw, firewalld, nftables, iptables, plesk, docker, container, sudo, root]
screens: [security/firewall]
---
# Firewall

Shows which firewall leads the host and which ports can be reached from outside. The page only reads: it changes no rule and starts nothing.

The first panel names the firewall (ufw, firewalld, nftables, iptables, the firewall of Plesk, or none found), who leads it, whether the rules were read, and whether Docker works through iptables or nftables. Who leads it is one of three: qhost can lead it, qhost only assesses it, or another tool such as Plesk leads it. In the last two qhost never changes a rule. A firewall outside the host, such as one in the panel of your provider, cannot be seen from here.

The second panel lists every port that listens or that Docker publishes: port and protocol, address, origin and what the firewall does with it. The origin is a program of the host with the account it runs as, or a container with its engine. A port that Docker publishes may be reachable even where the rules of the firewall would block it, so the page lists those ports as well.

The page reads when it opens, without root: the firewall, who leads it, Docker and the ports with their origin. Only the rules of the firewall need root. Without them the page cannot say whether a port is let through, shows it as unknown and says so. {reload} then asks first: the question shows the exact command, `sudo qhost host firewall --output json`, and {yes} runs it with sudo. sudo asks for your password on the terminal itself, the interface never sees it. The command only reads. You can also run `sudo qhost host firewall` yourself in another terminal. Where the interface runs as root, it reads the rules at once.

- {reload} reads the firewall and the ports again.

Details: `qhost host firewall --help`, `qhost help host-admin`.
