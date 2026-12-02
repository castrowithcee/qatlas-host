---
title: New, rename and copy
order: 9
keywords: [file, folder, new, create, rename, copy, name, browser]
screens: [title:title.filenew, title:title.filerename, title:title.filecopy]
---
# New, rename and copy

These forms change one entry of the folder the file browser shows. Each has one name field. New also asks what to create, an empty file or a folder.

- {next} and {prev} move between the fields.
- {save} checks the name and asks for the change. {yes} then runs the exact sudo command shown.
- {back} discards the form.

The name must be one new name in this folder: not empty, not . or .., without a slash or control character.

If the form says the folder was not read yet, read it again with {reload}.

The copy lies in the same folder and gets the owner and group of that folder.

Details: `qhost help host-tui`
