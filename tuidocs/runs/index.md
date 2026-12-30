---
title: Runs
order: 5
keywords: [runs, history, update, rollback, filter, log]
screens: [deployment/runs]
---
# Runs

The list shows the runs of the deploy service, newest first, with stack, start, result, trigger, duration, run ID and tag.

- {enter} opens the log of the run under the cursor.
- {filter} limits the list to the stack marked in Stacks, and shows all stacks again when pressed once more. Without a marked stack it only shows a warning.
- {cancelrun} cancels the run under the cursor while it is going, after a question. Any other run is left alone.
- {rollback} returns the stack to the state before the run and opens a question about the data of the stack. Any run other than a succeeded or not ready update or promotion run only shows a warning.
- {servicelog} opens the log of the deploy service.
- {stackdetail} opens the detail of the stack of the run under the cursor.
- {search} filters the list by what you type. {enter} keeps the filter and {back} clears it.
- {up}, {down}, {pageup}, {pagedown}, {first} and {last} move the cursor.
- {reload} reads the runs again.
- {menu} and a name go to another area.

A run that is still going shows as running.
A run that started the stack but whose HTTP check stayed red shows as started, not ready, in the warning colour: nothing was rolled back, and it is not a success.

Details: `qhost help runs`, `man qhost-stack-runs`.
