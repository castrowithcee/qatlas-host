---
title: Cancel run
order: 4
keywords: [cancel, run, abort, rollback, backup, cancelled]
screens: [title:title.cancelrun]
---
# Cancel run

This question ends the run of a stack that is going. It is offered from Stacks, the stack detail and Runs, and only while the stack has such a run.

- {yes} cancels the run. Without root it shows the exact sudo command first.
- {no} cancels the question and leaves the run alone.

A run that still waits for its turn, or that checks the data directories or pulls the images, ends as failed and the stack stays as it was. A run that already stopped the stack or went further is rolled back as after any failure: the data is restored from the backup of the run where there is one, and the stack folder is put back to its deployed state. A rollback that is already running always runs to its end, and the key then reports that the run cannot be cancelled.

The command returns at once. The run ends with the reason cancelled, and Runs shows its result. Start the stack again with deploy in Stacks.

Details: `qhost help runs`, `man qhost-stack-cancel`.
