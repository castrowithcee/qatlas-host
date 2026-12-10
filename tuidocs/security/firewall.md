---
title: Firewall
order: 12
keywords: [firewall, ports, ufw, firewalld, nftables, iptables, plesk, docker, container, sudo, root]
screens: [security/firewall]
---
# Firewall

Shows which firewall leads the host and which ports can be reached from outside. Where qhost leads the firewall, you can also open and close ports here.

The first panel names the firewall (ufw, firewalld, nftables, iptables, the firewall of Plesk, or none found), who leads it, whether the rules were read, and whether Docker works through iptables or nftables. Who leads it is one of three: qhost can lead it, qhost only assesses it, or another tool such as Plesk leads it. In the last two qhost never changes a rule. A firewall outside the host, such as one in the panel of your provider, cannot be seen from here.

The second panel lists every port that listens or that Docker publishes: port and protocol, address, origin and what the firewall does with it. The origin is a program of the host with the account it runs as, or a container with its engine. A port that Docker publishes may be reachable even where the rules of the firewall would block it, so the page lists those ports as well.

The page reads when it opens, without root: the firewall, who leads it, Docker and the ports with their origin. Only the rules of the firewall need root. With the rules read, the list also shows a port that ufw opens for everyone while nothing listens on it yet, marked "open in the firewall, nothing listens", with its reason. Without them the page cannot say whether a port is let through, shows it as unknown and says so. {reload} then asks first: the question shows the exact command, `sudo qhost host firewall --output json`, and {yes} runs it with sudo. sudo asks for your password on the terminal itself, the interface never sees it. The command only reads. You can also run `sudo qhost host firewall` yourself in another terminal. Where the interface runs as root, it reads the rules at once.

- {reload} reads the firewall and the ports again.
- {new} opens a port: you enter the port, the protocol and a reason. The reason is required and becomes the comment of the ufw rule, so anyone who reads the firewall later sees why the port is open. The list shows it next to the port.
- {delete} closes a port that the firewall lets through. The port of the SSH server is never closed.
- {edit} turns on the firewall for containers, while it is off (see below).

- {edit} saves the reason for a port that the page lists, where qhost does not lead the firewall (firewalld, nftables, iptables, Plesk). Such a firewall has no note on a rule, so qhost keeps the reason in its own file, `/etc/qhost/port-reasons.json`, and changes nothing in the firewall. The list shows it next to the port, as for ufw.

The buttons to open and close appear only where ufw is the firewall and qhost leads it. Where it does not, the page only reads, except for the reason, and says so. Each change asks first, shows the exact `sudo qhost host apply` command and can be undone on Host > Changes. After every change qhost writes the list of open ports to `/etc/qhost-deploy/firewall-ports.json` for the deploy instances. The page then reads the firewall again with sudo.

## Firewall for containers

Docker publishes the ports of its containers past the rules of ufw and of firewalld, so a port a container publishes is reachable from the internet even if the firewall does not allow it. The row "Firewall for containers" says whether this is changed: on, off, or not known (the files of ufw can be read as root only). Under firewalld the row can also say "set up, but not loaded since the start": the table below should be there but is not, for example because SELinux stopped the unit that loads it. The page then shows this as a finding, and Docker lets the ports through past firewalld again until you fix the unit (`systemctl status qhost-firewall-containers.service`). Where a unit of that name exists that qhost did not write, qhost leaves it as it is and does not offer the key.

{edit} turns it on. qhost then opens every port that containers publish at that moment in ufw, with the reason "published by Docker", so that everything that runs stays reachable. It writes rules for the chain `DOCKER-USER` into `/etc/ufw/after.rules` and `/etc/ufw/after6.rules` (IPv6 too) and reloads ufw. The rules let existing connections continue and let a new connection reach a container only on a port that ufw allows. From then on a port that a container publishes later stays closed until you open it with {new}, like any other port. After every opening or closing of a port qhost writes the rules again and reloads ufw. The question shows the exact commands, and the change can be undone on Host > Changes: undo removes the rules and closes the ports it opened. Uninstalling qhost removes the rules as well.

Under firewalld {edit} works differently in the background, because firewalld accepts Docker's connections before its zones apply. qhost first opens in firewalld every port that containers publish at that moment and that firewalld does not open yet, with the reason "published by Docker". Then it writes its own nftables table `inet qhost` to `/etc/qhost/firewall-containers.nft` and a unit `qhost-firewall-containers.service` in `/etc/systemd/system`, which loads the table at every start, after firewalld and before Docker, and starts it. The table lets a new connection reach a container only on a port that firewalld opens. A reload of firewalld does not touch the table, and qhost never reloads firewalld. The unit is no service of qhost: the system runs it, and it keeps working without qhost. After every opening or closing of a port qhost writes the file again and loads it. Undo and uninstalling qhost remove the table, the unit and the file; the ports opened for Docker stay open after uninstalling.

Limits: it works for the Docker engine that runs as a service of the system and writes its rules with iptables. Where Docker uses nftables or is set not to write firewall rules, qhost only assesses the ports and says so, and the key does not appear. Rootless Docker needs nothing, its ports already pass through ufw. qhost does not turn it on where `DOCKER-USER` holds rules of another tool.

Details: `qhost host firewall --help`, `qhost help host-admin`.
