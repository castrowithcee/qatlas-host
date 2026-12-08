---
title: Permissions of a folder
order: 9
keywords: [permissions, rights, owner, group, mode, acl, change]
screens: ["system/folders/rights", "title:title.changefolder"]
---
# Permissions of a folder

The page shows what was read for the marked entry: the real path behind a link, the type, what the owner, the group and everyone else may do, the mode, the ACL entries with what each really grants and the default for new files, and a note on special bits. With an ACL, the group level is the upper limit of every entry.

- {edit} opens the form to change a folder. A file cannot be changed here, and nothing inside a .git folder.
- {acl} opens the form for the access list of the folder.
- {reload} reads the permissions again.
- {back} returns to the browser.

In the change form:

- {left} and {right} step through a choice, {next} and {prev} move between fields.
- {save} leads to the question with the commands and {back} discards the form.

Everything below it set to yes changes every file and folder inside too, and the question shows their number first.

Details: `qhost help host-tui`, `man qhost-host-folder`.
