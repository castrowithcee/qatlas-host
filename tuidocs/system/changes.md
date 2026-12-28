---
title: Changes
order: 10
keywords: [changes, journal, undo, history]
screens: [host/changes]
---
# Changes

The list shows the latest changes of the host from its journal, newest first: time, who made it ("Qatlas Host itself" for a change the automatic reaction made, see Security > Unusual activity), the change in a sentence, the result and whether an undo is possible. Below it the marked entry shows its undo as a sentence and the exact commands.

- {up} and {down} mark an entry, {search} filters the list.
- {enter} asks to undo the marked change. The question shows the commands, {yes} runs them with sudo and {no} drops the undo.
- {reload} reads the journal again, through sudo after a question.

Only root can read the journal, so the page first asks you to press {reload}.
An undo is itself in the journal and cannot be undone. For an entry without undo, {enter} explains why.

Details: `qhost help host-tui`, `man qhost-host-undo`.
