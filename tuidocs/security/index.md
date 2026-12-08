---
title: Security
order: 11
keywords: [security, ssh, harden, key, password, root, login, confirm, deadline]
screens: [security]
---
# Security

The main point for what protects the host from the outside. Its first page is SSH: how people may log in to this host, and the button that allows SSH keys only.

The page shows the four settings the SSH server uses now, as `sshd -T` reports them: login with a password, login with a typed answer (keyboard-interactive), login as root and login with a key. Reading them needs root. Where the interface does not run as root, {reload} asks for the sudo password and reads them.

- {edit} hardens SSH: only keys, no password, no login as root. It asks first and shows the exact commands. {yes} hands the terminal to `sudo qhost host apply --revert-after 10m`.
- {reload} reads the settings again.

qhost writes one file, `/etc/ssh/sshd_config.d/00-qhost-hardening.conf`, checks the configuration with `sshd -t` and `sshd -T`, and tells SSH to read it again. Open sessions stay open. qhost refuses when the main SSH configuration does not read that folder, and when you, who run the change, have no SSH key stored: nobody could log in with a password any more.

A wrong setup could lock everyone out, so the change is taken back after 10 minutes unless you confirm it. Log in anew with your key from another terminal, a login that began after the change, and run `sudo qhost host confirm <journal-id>`. The Overview lists the change under "Waiting for your confirmation" with the time left. The System > Changes page can also undo it at any time.

Details: `qhost help host-tui`, `qhost help host-admin`.
