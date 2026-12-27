---
title: Changed by hand
order: 15
keywords: [software, recipe, changed, by hand, overwrite, replace, difference]
screens: [title:title.changedbyhand]
---
# Changed by hand

A change that would overwrite or remove a file of a recipe that no longer is what Qatlas Host wrote stops before anything runs. This question names each such file and shows the difference: lines with - are yours and would be lost, lines with + are what Qatlas Host writes. Values that may be secret are masked. A raised image version of a container recipe is no change by hand and is never lowered.

- {no} cancels and keeps your files. It is the default.
- {yes} replaces exactly the content shown and runs the change again. If a file changed once more meanwhile, you are asked again. An undo of the change brings your version back. If it belongs to a stack and was not committed, it stays uncommitted, and the stack is not rolled out until you commit or discard it.
- {up}, {down}, {pageup}, {pagedown}, {first} and {last} scroll the difference.

A file that would be removed and has a change that is not committed cannot be replaced: commit or discard it in the area Changes first.

Details: `qhost help software-recipes`
