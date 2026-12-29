---
title: Security
order: 11
keywords: [security, assessment, score, ssh, firewall, unusual activity, ports, harden, login, host]
screens: [security]
---
# Security

The main point for what protects the host from the outside. It has five pages, below the main point in the sidebar:

- **Assessment:** what needs attention on the host, most urgent first, with a score above the list. Findings can be fixed where Qatlas Host can, or accepted with a reason.
- **SSH:** how people may log in to this host, and the button that allows SSH keys only.
- **Firewall:** two sections. Rules and ports shows which firewall leads the host and which ports can be reached from outside. Opening and closing ports needs a reason and a confirmation. Blocked addresses lists what fail2ban and CrowdSec block and lifts a block after a confirmation.
- **Unusual activity:** what the security watch found: logins from new places, many failed logins, logins as root, new administrators, new SSH keys and newly opened ports. An administrator can mark a place as known and can switch on the automatic reaction, which answers a suspicion of a break-in by itself; it is off at first.
- **First setup:** secures a new host step by step: an administrator with an SSH key, a test of the login, then no login with a password or as root, then firewall, automatic updates, fail2ban and the parts of Qatlas Host, each skippable. It runs with `sudo qhost setup`.

SSH needs root to read. The Firewall page reads without root what any user can see and needs root only for the rules of the firewall. Unusual activity reads without root too; marking a place as known runs `sudo qhost host security known`. Where the interface does not run as root, {reload} asks first and shows the exact `sudo` command; nothing runs before you confirm.

Details: `qhost help host-tui`, `qhost help host-admin`.
