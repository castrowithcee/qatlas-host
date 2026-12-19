---
title: Handover from the command line
order: 30
keywords: [handover, move, stack, control station, start, continue, show, cancel, source, target]
screens: []
---
# Handover from the command line

This station leads the move of a stack from one coupled host to another only on the command line for now. This screen offers no keys for it. Both hosts need the role propose for this station.

- `qhost control handover start <stack> --from <host> --to <host>` has the target make a key for this move and proposes the export on the source.
- `qhost control handover continue` does the next step the states of both hosts allow: it passes the archive on, proposes the import and, once the stack runs on the target, proposes the removal on the source. `--wait` goes on until an approval is missing.
- `qhost control handover show` asks both hosts and says what is next. `cancel` ends the handover, the target first, and the source starts the stack again when it ran before.

An administrator of each host approves every step there, in Deployment > Proposals, and sees the whole effect first. The station keeps nothing of the handover and cannot read the archive. A handover expires after 48 hours.

Details: `qhost help stack-move`, `qhost control handover --help`.
