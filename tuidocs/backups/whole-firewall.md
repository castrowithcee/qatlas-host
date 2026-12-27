---
title: "13. Open ports of the firewall"
order: 33
keywords: [firewall, ports, confirm, time limit]
screens: [backups/whole/firewall]
---
# 13. Open ports of the firewall

Opens the ports that were open for everyone on the old server, with the firewall of this one. Nothing is closed, and the way SSH is reached never changes.

The change has a time limit of 10 minutes. The page then shows until when it is taken back. To keep it:

1. Leave this session open.
2. Log in again over SSH from a second terminal.
3. Start Qatlas Host there and open this page. It stands at this step.
4. {enter} confirms.

Without that everything is taken back by itself, also when your session ends. Same on the command line: `sudo qhost backup restore-firewall`, then `sudo qhost host confirm`.
