---
title: Move check of a stack
order: 15
keywords: [move, move check, export, import, another host, blocks, warnings, routes, ports, images]
screens: ["title:title.movecheck"]
---
# Move check of a stack

{movecheck} shows what moving the stack to another host would take along and what stops it. It only reads: nothing is changed, copied or started. For a stack of a rootless engine the sheet names the engine first: that stack goes only into a rootless engine of the other host. The sheet opens at once and fills as soon as the check is done. Scroll it with the arrow keys, and {no} or {enter} closes it.

The sheet starts with the verdict:

- **Export to another host** is possible, blocked, or not clear yet.
- **Import into a source that exists** is possible, possible only as a source of its own, blocked, or not clear yet.

Not clear yet means that a part which can hide a block could not be checked. Clear the parts listed at the end first, then check again.

Below the verdict:

- **Blocks** stop the move. Each one says why, what to do and which names it concerns. A block marked as stopping only the import into a source that exists leaves the import as a source of its own open.
- **Warnings** do not stop the move, but name what stays behind on this host, such as webhooks, grants, logins for registries or external networks and volumes. A system path such as the Docker socket or the time zone of the host (/var/run/docker.sock, /run/docker.sock, /etc/localtime, /etc/timezone, and /proc, /sys and /dev with all below) only warns: it does not move, and the other host must have it. Any other folder outside the stack folder is a block.
- **Routes**, **ports** and **images** are what goes along. A port shows whether the firewall lets everyone reach it and the reason the firewall has for it. An image shows its architecture, which must fit the other host.
- **Could not be checked** names every part that could not be read, with the reason.

A failed check shows its error in the sheet. A service that is too old to know the check says so.

Details: `man qhost-stack-move-check`.
