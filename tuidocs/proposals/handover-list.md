---
title: Handovers under way
order: 9
keywords: [handover, move, stack, needs-admin, resolve, state, fingerprint, checksum, expires, note]
screens: ["deployment/proposals/handover", "title:title.hovresolve"]
---
# Handovers under way

While a control station leads the move of a stack to or from this host, the list of the proposals shows the handover below the proposals, as long as it runs. Without any it shows nothing. Opening a row shows the side (out gives the stack away, in takes it), the stack, the name of the other host, the station, the state, the fingerprint of the key and the SHA-256 checksum of the archive, which must be the same on both hosts, how much of the archive arrived, the proposal, when it ends and a note.

The state needs-admin stands out: the handover waits for a person.

- On the source host, nobody told whether the stack runs on the other host. Find out. If it does not, start it here with `sudo qhost stack start <stack>`. If it does, remove it here. The handover then ends by itself.
- On the target host, an import broke off or nobody reported its end. Look at the stack here and at its data first. {approve} then asks whether the stack runs rightly here or nothing of it is left, and reports that after you confirm the command shown. The command is refused when the stack contradicts your answer.

A stack that stands still for a handover says so in its detail under Stopped.

Details: `qhost stack handover list`, `qhost stack handover resolve --help`.
