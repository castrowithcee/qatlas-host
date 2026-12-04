---
title: Resolve a merge conflict
order: 14
keywords: [conflict, resolve, merge, mine, theirs, edit, markers, commit merge, push]
screens: [title:title.resolve, title:title.commitmerge]
---
# Resolve a merge conflict

While a merge is open in a stack folder, the changes list marks each unmerged path with a ! and offers these keys for the marked path. Any other open operation, such as a rebase or a cherry-pick, can only be aborted.

- {takemine} takes the file of the branch that is checked out. {taketheirs} takes the file of the merged branch. A branch without that file deletes it. Edits in the file are lost.
- {editconflict} hands the file to your editor. After saving, the question asks to resolve the path with the file as you edited it. The file must have no conflict markers left, else nothing is changed and the refusal names the file.

Every resolution asks first. Without root the question shows the sudo command that Yes runs; the command reads the merge itself, as root does. If the merge or the file changed since the list was read, nothing is changed and the list is read again. A run of a stack of the folder under way refuses it.

When no path is left in conflict, {commitmerge} commits the merge. The question says that the merge is pushed to the remote and that there is no undo afterwards. qhost checks that every stack of the folder loads and that no secret goes along. The merge is committed with both parents and the stacks run again. Until the commit, {abortconflict} takes the whole merge back.

Details: `qhost help sources`, `man qhost-source-resolve`, `man qhost-source-commit-merge`.
