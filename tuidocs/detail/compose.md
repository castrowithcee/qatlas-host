---
title: Compose files of a stack
order: 4
keywords: [compose, files]
screens: ["title:title.compose", "title:title.composefiles"]
---
# Compose files of a stack

This form sets the compose files of the stack. Compose merges them in the order of the list, and a later file overrides an earlier one. An empty list uses the files Compose finds itself. Saving changes only the compose files. The files act from the next deployment.

- The form is a page of the stack detail and reads the settings each time it opens. Its fields show at once, {down} or a click leads into it, and {composeform} opens it with the focus in it.
- {enter} on the field opens the editor of the list. An entry is a file name relative to the stack folder, for example compose.yaml. It must not start with a dash, and a stack has at most 16 files.
- {new} adds a file, {edit} changes the one under the cursor and {delete} removes it.
- {moveup} and {movedown} move the entry, because the order decides which file wins.
- {back} closes the editor and writes the entries to the field.
- In the form of an entry, {save} applies it and {back} discards it.
- {save} in the main form checks the entries and opens a question that lists only the changed fields with old and new value. A save without a change is refused. {yes} commits the new settings in the stack folder and pushes where the folder has a remote. {no} or {enter} cancels.
- In the main form, {back} discards the changes and leads to the sub-tab line. With changes it asks first, as does a change of page or area.

Details: `qhost help stack-settings`
