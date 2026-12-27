---
title: Moving stacks
order: 45
keywords: [move, stacks, target, source, approval, progress, cancel]
screens: [control/control/moveselect, control/control/movetarget, control/control/movepreview, control/control/moveprogress, control/control/moves, "title:title.ctlmovestart", "title:title.ctlmovecancel"]
---
# Moving stacks

Several stacks of one coupled host move to another, one after the other, each with its own handover. Both hosts need the role propose for this station and a current version of Qatlas Host. This station keeps no key and no archive.

1. In the view of the source host, {ctlmove} shows its stacks. {toggle} ticks the stacks that move, {enter} goes on to the target.
2. The target list shows every other coupled host and why one cannot take part. {enter} compares the stacks with the target.
3. The comparison lists what blocks each stack, then possible conflicts, notes and what fits. It stops nothing. {enter} starts the move after a question.
4. The progress shows each stack with its step. When an approval is missing it names the host and the fingerprint or checksum to compare. An administrator approves there under Deployment, Proposals.

A stack that fails stays on the source and the next one begins. After the move the progress names what is left to do outside of Qatlas Host, such as DNS records. {ctlmovecancel} cancels after a question that says what happens to each stack.

{ctlmoves} lists the running and finished moves, also after a restart. {reload} reads the page again, {back} goes one step back.

The host service goes on with a move by itself, also after a restart.
