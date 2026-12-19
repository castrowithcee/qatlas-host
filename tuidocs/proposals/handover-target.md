---
title: Handover of a stack, target host
order: 7
keywords: [handover, move, stack, import, target, host B, checksum, sha256, source, folder, control station]
screens: ["title:title.hovimport", "title:title.hovimportinto"]
---
# Handover of a stack, target host

On the host that takes the stack, an administrator approves the import as a proposal of a control station. The archive is encrypted for a key of this host that never leaves it, and it is not trusted: the preview and all checks of an import by hand apply.

First you choose where the stack goes. "A new stack folder of its own" uses the folder you give, or /srv and the name of the stack when the field stays empty. Any other choice puts the stack as a folder into that source. {save} goes on, {back} cancels.

Then the first command opens the archive, changes nothing and prints the whole preview: routes, ports, paths and warnings. Read and scroll it with {up} and {down}. At the top stands the SHA-256 checksum of the archive. Compare it with the one the source host shows: Deployment > Proposals there, or `qhost stack handover list`. If they differ, reject the proposal, because the archive does not come from there. A preview with a block cannot be approved: the sheet says why. {yes} goes on to the last command, which sets the stack up and starts it. If a step fails or the effect changed, everything is taken back and the stack starts again on the source.

When the stack ran its first run, this host tells the control station, which may then propose to remove the stack from the source.

Details: `qhost help stack-move`, `qhost stack handover list`.
