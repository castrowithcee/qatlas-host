---
title: First setup
order: 14
keywords: [first setup, setup, administrator, ssh key, password, root, lock, harden, port, test, login, sudo qhost setup]
screens: ["security/setup", "title:title.firstsetupadmin"]
---
# First setup

Secures a new host right after the installation, one step at a time. `sudo qhost setup` opens the interface on this page; anywhere else the page only says how to start it. The page lists the steps with what is done and below them the next step in a few sentences. Each step reads the host again first, so a step that is done shows as done and only what is missing is offered. On a host that is set up already, every step shows as done and nothing changes.

{enter} runs the next step. Every change asks first with a sentence and the exact commands, runs as an action of `qhost host apply` and goes into the journal; a password or key never shows in a command line, a log or the journal.

1. **Administrator:** the form asks for the name, a password and the SSH keys. Paste keys or tick the keys stored for root, which the provider often puts there. Leave both password fields empty and qhost makes a random password, which the question shows only this once. qhost creates the user (`user.create`), makes it an administrator with sudo (`user.set-admin`) and stores the keys (`user.add-key`). At the first login the administrator must choose a new password.
2. **Test:** log in as the administrator with your key from a new terminal. qhost waits for that login and only then goes on. The rest runs in that new login: run `sudo qhost setup` there. The session of root is no longer needed.
3. **Keys only:** SSH lets people in with a key only, no password and no login as root (`ssh.harden`). Open sessions stay open.
4. **root:** the password of root is locked (`user.lock root`). Only the password: cron jobs of root and sudo keep working. qhost refuses unless another administrator with a key and a password exists.
5. **Port (optional):** once the steps above are done, {enter} offers to move SSH to another port, with a random free port as suggestion. qhost opens it in ufw where it leads the firewall and lets SSH listen on both ports for 10 minutes. Open a new SSH connection through the new port and run `sudo qhost setup` there: {enter} confirms the change from that login and then lets SSH listen on the new port only. Open the new port at your provider too.

Details: `qhost help host-admin`, `qhost setup --help`.
