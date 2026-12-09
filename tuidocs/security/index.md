---
title: Security
order: 11
keywords: [security, assessment, score, ssh, firewall, ports, harden, login, host]
screens: [security]
---
# Security

The main point for what protects the host from the outside. It has three pages, as tabs below the main point:

- **Assessment:** what needs attention on the host, most urgent first, with a score above the list. Findings can be fixed where qhost can, or accepted with a reason.
- **SSH:** how people may log in to this host, and the button that allows SSH keys only.
- **Firewall:** which firewall leads the host and which ports can be reached from outside. Opening and closing ports needs a reason and a confirmation.

SSH needs root to read. The Firewall page reads without root what any user can see and needs root only for the rules of the firewall. Where the interface does not run as root, {reload} asks first and shows the exact `sudo` command; nothing runs before you confirm.

Details: `qhost help host-tui`, `qhost help host-admin`.
