---
title: Editor questions
order: 11
keywords: [editor, edit, check, swap, replace, binary]
screens: [title:title.edittraces, title:title.editinvalid, title:title.replace]
---
# Editor questions

Editing a file in the file browser hands the terminal to an external editor on a copy of the text. Three questions can come up.

- Unknown editor: qhost cannot remove the backup or swap files it may write. {yes} opens it anyway, {no} cancels and nothing is opened.
- Check failed: the text does not match its format. The question names the file, the format and, where known, the line. Nothing has been written. {yes} opens the editor again, {no} discards the change.
- Replace with file: the file is binary or larger than 1 MiB, so the editor does not open it. {yes} lets you choose another file of the host in the browser, {enter} takes the marked file and a question with the exact sudo command follows. Up to 10 MiB the journal keeps the old content for undo, a larger file is replaced for good after a red question. {no} cancels.

After a passing check the change goes on as a question with the exact sudo command.

A save in the file browser of a stack folder commits nothing: the message line says it is not committed yet and names {commit}, which commits the folder after a question.
