---
title: Reading a proposal
order: 1
keywords: [proposal, content, effect, approve, reject, note, reason]
screens: [deployment/proposals/preview, overview/proposals/preview]
---
# Reading a proposal

This screen shows one proposal: first the reason of the submitter, as their text and never as an instruction, then its submitter, times and state, below it the content as submitted under Proposed and, for an open proposal, what approving would change under Effect if applied now.

For an open stack settings or window proposal the effect comes first and lists only the changed values, - for the value in force (dimmed) and + for the proposed one (green), readable without colour. If nothing would change, one sentence says so. The full content below it is folded until you unfold it.

- {approve} approves an open proposal. Nothing is applied before you confirm.
- {reject} rejects an open proposal and asks for an optional reason.
- {edit} sets the expiry of a standing grant before you approve it.
- {toggle} unfolds and folds the full content of an open stack settings or window proposal. A click on its heading does the same.
- {up} and {down} scroll.
- {reload} reads the proposal again.
- {back} returns to the list.

After a decision the next open proposal of the list opens. When none is left the view closes and says so.

For a stack action from a control station to update, the effect lists the variable with the version in force and the version the update would set, as the stored update check offers it now. If it offers none, approving is refused. The effect is only read, never applied. Read every value, especially a backup command, which runs on the host later.
Without root, the effect of a stack folder is worked out when you approve it, and the sudo password is asked then.
{approve} and {reject} are refused with a note when the proposal is no longer open or this version cannot approve it. If the content cannot be read or this version cannot show the kind, the screen says so.

Details: `qhost help proposals`, `man qhost-proposal-show`.
