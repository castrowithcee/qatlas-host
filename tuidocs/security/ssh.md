---
title: SSH
order: 10
keywords: [ssh, vpn, harden, key, password, root, login, confirm, deadline, port, firewall, provider]
screens: [security/ssh, "title:title.sshport"]
---
# SSH

How people may log in to this host, the button that allows SSH keys only, and the port SSH listens on.

The page shows the four settings the SSH server uses now, as `sshd -T` reports them: login with a password, login with a typed answer (keyboard-interactive), login as root and login with a key. Reading them needs root. Where the interface does not run as root, {reload} asks for the sudo password and reads them.

- {edit} hardens SSH: only keys, no password, no login as root. It asks first and shows the exact commands. {yes} hands the terminal to `sudo qhost host apply --revert-after 10m`.
- {reload} reads the settings again.

Qatlas Host writes one file, `/etc/ssh/sshd_config.d/00-qhost-hardening.conf`, checks the configuration with `sshd -t` and `sshd -T`, and tells SSH to read it again. Open sessions stay open. Qatlas Host refuses when the main SSH configuration does not read that folder, and when you, who run the change, have no SSH key stored: nobody could log in with a password any more.

A wrong setup could lock everyone out, so the change is taken back after 10 minutes unless you confirm it. Log in anew with your key from another terminal, a login that began after the change, and run `sudo qhost host confirm <journal-id>`. The Overview lists the change under "Waiting for your confirmation" with the time left. The System > Changes page can also undo it at any time.

## Change the port

A port other than 22 keeps the bots away that try only the standard port. {new} opens the form with a random free port between 10000 and 32767 that is no well-known port. The page shows where SSH listens now. The page leads through the steps, each one asked first with its exact commands:

1. {yes} in the form lets Qatlas Host open the new port in the firewall (`firewall.open`, only where ufw leads the firewall), then let SSH listen on the old and the new port (`ssh.port`). It writes `/etc/ssh/sshd_config.d/00-qhost-port.conf`, and on a host where `ssh.socket` starts SSH also `/etc/systemd/system/ssh.socket.d/qhost-port.conf`, checks the configuration with `sshd -t` and reloads SSH. Open sessions stay open. The change is taken back after 10 minutes unless you confirm it.
2. The page then shows the time left and the exact command. Open a new SSH connection through the new port, for example `ssh -p <port> <user>@<host>`, and confirm there with `sudo qhost host confirm <journal-id>`, or open Qatlas Host in that connection and press {new} ("confirm port change"). Only a login through the new port confirms, and only then is it certain that the port can be reached. A change that did not finish cannot be confirmed: the page then shows when it is taken back, and {new} leads to the journal under Host > Changes.
3. Once the change is confirmed and this instance of Qatlas Host runs in a login through the new port, {new} offers "finish port change": SSH then listens on the new port only (`ssh.port-finish`), and where ufw leads the firewall Qatlas Host closes the old port (`firewall.close`). Qatlas Host never offers the step earlier, and the actions refuse it as well.

The two firewall steps are outside the 10 minutes, because the helper that takes a change back cannot change ufw. If the change is taken back, the rule for the new port stays: close it on the Firewall page.

A firewall of your provider, for example in its web panel, is outside this host: Qatlas Host can neither see nor change it. Open the new port there too before you log in through it, and close the old port there afterwards. Where Qatlas Host does not lead the firewall (it leads ufw only), the page says so and you open and close the ports in that firewall yourself.

## Close SSH to the outside

SSH is open to everyone until you close it, and nothing here closes it on its own. On a host that is the hub or a member of your own VPN, where ufw or firewalld leads the firewall and SSH listens on one port, the page shows the section "SSH from outside": open to everyone, only through the VPN, or closed and waiting for confirmation. {sshvpn} ("SSH via VPN only") asks first and shows the exact commands. Qatlas Host then adds a firewall rule that lets only the network of your VPN reach the SSH port and removes the rule that lets everyone in. Logins that are open stay open.

If the VPN stops working, nobody can log in over the network any more: only the console of your provider gets you back in. So the change is taken back after 10 minutes unless you confirm it. Open a new SSH login through the VPN, one that began after the change, and run `sudo qhost host confirm <journal-id>` there, or confirm in the Overview of that login. A login from outside the VPN cannot confirm. The page shows the time left. A closing that did not finish cannot be confirmed: the page then shows when it is taken back, and the journal under Host > Changes lets you do it earlier.

Once SSH is closed, also while the closing still waits, {sshvpn} ("open SSH to everyone") opens SSH to everyone again at any time, without a deadline and without a confirmation. Your provider's firewall is outside this host: if it blocks SSH, nothing here changes that.

Details: `qhost help host-tui`, `qhost help host-admin`.
