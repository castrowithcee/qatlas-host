---
title: First setup
order: 14
keywords: [first setup, setup, administrator, ssh key, password, root, lock, harden, port, test, login, sudo qhost setup, firewall, ufw, updates, fail2ban, areas, skip]
screens: ["security/setup", "title:title.firstsetupadmin", "title:title.fsareas"]
---
# First setup

Secures a new host right after the installation, one step at a time. `sudo qhost setup` opens the interface on this page; anywhere else the page only says how to start it. The page lists the steps with what is done and below them the next step in a few sentences. Each step reads the host again first, so a step that is done shows as done and only what is missing is offered. On a host that is set up already, every step shows as done and nothing changes.

{enter} runs the next step, {skip} leaves an optional one for later, {fsfile} takes a setup file instead (see Setup from a file). Every change asks first with a sentence and the exact commands, runs as an action of `qhost host apply` and goes into the journal; a password or key never shows in a command line, a log or the journal.

1. **Administrator:** the form asks for the name, a password and the SSH keys. Paste keys or tick the keys stored for root, which the provider often puts there. Leave both password fields empty and Qatlas Host makes a random password, which the question shows only this once. Qatlas Host creates the user (`user.create`), makes it an administrator with sudo (`user.set-admin`) and stores the keys (`user.add-key`). At the first login the administrator must choose a new password.
2. **Test:** log in as the administrator with your key from a new terminal. Qatlas Host waits for that login and only then goes on. The rest runs in that new login: run `sudo qhost setup` there. The session of root is no longer needed.
3. **Keys only:** SSH lets people in with a key only, no password and no login as root (`ssh.harden`). Open sessions stay open.
4. **root:** the password of root is locked (`user.lock root`). Only the password: cron jobs of root and sudo keep working. Qatlas Host refuses unless another administrator with a key and a password exists.
5. **Port (optional):** once the steps above are done, {enter} offers to move SSH to another port, with a random free port as suggestion. Qatlas Host opens it in ufw where it leads the firewall and lets SSH listen on both ports for 10 minutes. Open a new SSH connection through the new port and run `sudo qhost setup` there: {enter} confirms the change from that login and then lets SSH listen on the new port only. Open the new port at your provider too.

## The basics that follow

Once the steps above are done, the setup goes on with further basics, one step per screen. Each shows what Qatlas Host recommends and why, runs only after your answer and can be left for later with {skip}. A step that is done already, or does not apply on this host, shows as such and is not offered. What you skip stays on the list at the end.

6. **Firewall:** ufw is turned on (`firewall.enable`) with the port of SSH opened first, all other incoming connections blocked and ufw started at boot. Where Docker runs, the setup then offers the firewall for containers (`firewall.containers`), which opens the ports Docker publishes now in ufw so that nothing stops working; a host without Docker, with another Docker firewall backend or without the deploy service has nothing to turn on and the step drops out. The change is taken back after 10 minutes unless you confirm it: open a new SSH connection, run `sudo qhost setup` there and confirm. Where another firewall leads (nftables, iptables, firewalld, Plesk), Qatlas Host does not take it over: the row names it, and Security > Firewall shows what it lets in. On a host without apt the step does not apply.
7. **Restore from a backup:** offered only on a server without a connected backup target. {enter} leads to Backups > Restore a host, which brings an old server back onto this one. Leave it out with {skip} on a new server.
8. **Automatic security updates:** security updates only, no restart, at the time of the schedule (`updates.auto-setup`). Qatlas Host installs the system package for it if it is missing. Host > Updates changes this later.
9. **fail2ban:** blocks addresses that fail to log in again and again (`recipe.install fail2ban`, defaults of the recipe). It does not apply where fail2ban or CrowdSec runs already, and not without apt. The settings are under Software.
10. **Parts of Qatlas Host:** tick the parts this host uses, Deployment and Control. Hiding removes and stops nothing. Showing Deployment on a host without the deploy service goes on with its setup. The choice is the one of `qhost area`.

A change of the port or of the firewall that did not finish cannot be confirmed. The page then shows when the host takes it back and that Host > Changes lets you do it earlier.

The setup ends with the list of what is still open and where to do it, and points to regular backups (Backups) and the VPN (Network > VPN), which are not part of it.

Details: `qhost help host-admin`, `qhost setup --help`.
