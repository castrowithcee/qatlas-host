---
title: Commit stack by stack
order: 11
keywords: [changes, commit, tick, uncommitted, roll out, ready, several stacks, rolled back, not started]
screens: [deployment/changes, deployment/changes/progress, title:title.rollout, title:title.rolloutdone, title:title.localchanges]
---
# Commit stack by stack

Deployment > Changes lists what is not committed yet in every stack folder of every engine. Each stack is a row with its folder, the number of changed files and its state. Stacks that share a changed file are one row, and the files of a folder without a stack stand as "Other files".

- {enter} shows or hides the files of a row, and on a file its diff.
- {toggle} ticks a row. A row that is not ready cannot be ticked. {tickready} ticks every row that is ready.
- {commit} asks to commit the ticked rows, or the marked one without a tick.
- {changes} opens the changes of the folder, where a change is discarded, a conflict settled and a stack that does not load committed anyway. {back} leads back here.
- {search} filters the list, {reload} reads it again.

The state is ready or the reason why not: a conflict is open, a run is under way, the stack does not load, a path is no regular file, a file looks like a secret in a folder with a remote, or there are too many files. The panel below explains it for the marked row. A tick stays while the files of the row are the same. When they change, the tick goes and the message line says so.

The question names every row with its files and the one command that does all of it through sudo, also when the interface runs as root. {yes} starts it, {no} cancels.

Then each row in turn is checked, committed on its own, pushed where the folder has a remote, and rolled out, before the next one begins. The view shows the state of each stack and the log of the run under way:

- A stack that fails is taken back as always, and the rest goes on.
- After a push that fails, the rest of that folder does not start. Other folders go on.
- A row that changed since it was ticked does not start.
- {enter} opens the log of the marked stack in Runs. {back} closes the view, the work goes on. {commit} on the page or the mark in the header leads back to it.

At the end each stack says succeeded, rolled back, not ready, failed, committed without a run, or not started, with the reason. What did not start and is still ready stays ticked. If the view is closed by then, a message says how it ended, and {showlog} opens the result.

The page also opens from the mark "uncommitted" in the header, with {changes} on the row of a stack, which is then ticked, and with the answer {showchanges} after a refusal.

Details: `qhost help sources`, `man qhost-source-rollout`.
