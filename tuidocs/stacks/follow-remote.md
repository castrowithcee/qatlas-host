---
title: Follow the remote
order: 16
keywords: [follow, merge, remote, diverged, local commits, kept, ref, branch, poll]
screens: [title:title.follow, title:title.merge]
---
# Follow the remote

A stack folder whose working copy has commits its remote branch lacks, as after an aborted git pull with a local commit, cannot follow the remote: updates and settings refuse and the poll fails. {follow} on the row of the folder offers the way out. It shows only on a folder whose poll failed for that reason.

- The first question asks to read the plan. Nothing changes. Without root it shows the sudo command that Yes runs.
- The second question names the local commits and the stacks that are deployed again, and asks to follow. {yes} keeps the commits under a ref of their own and moves the branch to the remote commit. Changes that are not committed stay.
- The result names the ref. It stays until you delete it by hand, and `qhost source log` lists it.
- {no} cancels, and {enter} takes the marked answer, which is cancel.

If the branch or the remote moved since the plan, a run is active, a stack it touches has local changes or a merge, rebase or cherry-pick is open, nothing changes and the notice says why.

{merge} offers the other way out: it keeps the local commits in the branch. It asks the same two questions. {yes} on the second makes a merge commit of the local commits and the remote commit, pushes it and moves the branch to it. The result names the merge commit. The push cannot be undone. If both sides changed the same file, a secret is in a local commit or git is older than 2.38, nothing changes and the notice says why.

Details: `qhost help sources`, `man qhost-source-follow-remote`, `man qhost-source-merge-remote`.
