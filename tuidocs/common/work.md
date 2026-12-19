---
title: Running work
order: 13
keywords: [running, busy, work, run, update, maintenance window, progress, result, header]
screens: [title:title.work]
---
# Running work

While something runs, the header shows it at the right with a turning wait mark: an action of this interface with its stack, a change of a setting, a run or other work on a stack (such as a backup) of the deploy service whoever started it, and the work of the maintenance window, which names what it waits for while another heavy task of the host runs: another window, a backup, a host update or another heavy task. Each shows its running time. With more than one, the first is shown and the others are counted as +n. At rest the header shows nothing of it.

- {work} or a click on the mark opens this list of every work under way with its running time, and the ends still shown.
- {showlog} leads to the progress view of an update or a commit of stacks this interface started, where one runs.
- {no} and {enter} close the list.

When a work ends, the header shows for a few seconds how it ended: succeeded, not ready, failed, or ended where the result is not known. Then it is quiet again.

While work runs, the interface reads the state of the service every five seconds, else at its usual pace.
