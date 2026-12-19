---
title: Handover of a stack, source host
order: 6
keywords: [handover, move, stack, export, remove, source, host A, fingerprint, key, control station]
screens: ["title:title.hovexport", "title:title.hovremove", "title:title.hovremovename"]
---
# Handover of a stack, source host

A control station can lead the move of a stack from this host to another one. On the host that gives the stack away, an administrator approves two steps, each as its own proposal. The control station never reads the archive.

**Export.** Approving runs two commands through sudo. The first changes nothing: it prints the whole effect, which you read and scroll here with {up} and {down}, and a fingerprint of it. At the top stands the fingerprint of the key of the other host. Compare it with the one the other host shows: Deployment > Proposals there, or `qhost stack handover list`. If they differ, reject the proposal, because the archive, with every secret and all data of the stack, would be for another host. {yes} goes on, {no} cancels. The second command repeats the effect fingerprint, stops the stack, exports it and keeps the archive for the control station. The stack stays stopped until it runs on the other host or the handover ends. If the effect changed meanwhile, nothing is done.

**Removal.** It comes only after the other host reported the first run. Look at the stack there first. The sheet shows the plan of remove stack. Then you type the name of the stack and decide for each open port whether it is closed. Removing cannot be undone. Without this approval the stack stays here, stopped, and can be started again.

If a step fails or a proposal expires, the stack starts again here when it ran before. A handover that waits for an administrator shows how to go on in Deployment > Proposals.

Details: `qhost help stack-move`, `qhost stack handover list`.
