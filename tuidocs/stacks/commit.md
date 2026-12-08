---
title: Commit the changes
order: 11
keywords: [commit, push, refused, secrets, protected branch, runs]
screens: [title:title.commit, title:title.commitrefused, title:title.commitforce]
---
# Commit the changes

The question names the number of files and the folder, and lists the files. The normal run then deploys their stacks; files outside the stacks start no run.

- {yes} commits, and for a clone pushes. Without root the question shows the sudo command that Yes runs.
- {no} cancels, and {enter} takes the marked answer, which is cancel.
- {up} and {down} scroll the question.
- After the commit a notice says that the run of the stacks starts now. {showlog} opens Deployment > Runs, {no} closes the notice.
- A refused commit shows a notice with the reason and says that nothing was committed, and the list is read again. {no} or {enter} closes it.

A commit that would push secret-like files is refused. Keep secret values in secrets.env, which never leaves the host.
If the remote refuses the push, as a protected branch does, change that at the git platform.
If the folder moved on or a run of a stack of the files is under way, nothing is committed. Check the list, or commit again when the run has ended.
If a stack of the files no longer loads, a second question with a warning offers to commit anyway, so a broken compose file can be repaired. It needs root, the action log records it, and new files other than compose, .env and settings files stay refused.

Details: `qhost help sources`, `man qhost-source-commit`.
