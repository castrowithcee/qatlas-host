---
title: Abort a conflict
order: 13
keywords: [conflict, abort, merge, rebase, cherry-pick, unmerged]
screens: [title:title.abortconflict, title:title.conflictopen]
---
# Abort a conflict

A stack folder can hold a merge, rebase, cherry-pick, revert or mailbox apply that was left open, or unmerged paths after a conflicting stash pop. The changes list names the operation, for example "Merge open", and marks the unmerged paths with a !.

The question names the operation and the paths. Aborting takes the folder back to its state before the operation. Any resolution made by hand in these paths is lost and cannot be brought back. Files that are not versioned are not touched.

{yes} aborts. {no} cancels, and {enter} takes the marked answer, which is cancel.

Without root the question shows the sudo command that Yes runs. Afterwards the list is read again. If the conflict changed since the list was read, nothing is aborted and the list is read again. A run of a stack of the folder under way refuses the abort.

While a conflict is open, commit and discard are refused, and the refusal points to {abortconflict}.

Details: `qhost help sources`, `man qhost-source-abort`.
