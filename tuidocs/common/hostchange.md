---
title: Change with sudo
order: 5
keywords: [sudo, change, command, confirm, journal, undo]
screens: [title:title.hostchange]
---
# Change with sudo

This question comes before every change of the host that you start. The one exception is the automatic reaction on Security > Unusual activity, which acts without asking while you have switched it on. It shows a sentence on what changes, whether the change goes into the journal and can be undone, and the exact commands that run with root rights. Nothing runs without your confirmation.

- {yes} hands the terminal to sudo, which asks for your password itself. The command then checks every rule again.
- {no} cancels. Anything the change would have used, such as a typed password, is wiped.
- {up}, {down}, {pageup}, {pagedown}, {first} and {last} scroll a long question, which fills the workspace instead of a dialog.

Red marks a risk to root, a system account or a system group, and a delete.

Several commands run one after another. If there are more than fit, the question says how many more follow. The result follows in its own dialog.

Details: `qhost help host-tui`
