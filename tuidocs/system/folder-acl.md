---
title: Access list of a folder
order: 10
keywords: [acl, access list, user, group, default, undo]
screens: ["title:title.changeacl"]
---
# Access list of a folder

An access list gives one more user or group rights to a folder, on top of owner, group and everyone else. The form changes one entry at a time: for the folder itself or for what new files and folders inside it start with.

- {left} and {right} step through a choice, {next} and {prev} move between fields.
- {save} leads to the question, which shows what the entry is now and what it becomes, and {back} discards the form.

The group level of the folder is the upper limit of every entry. An entry that needs more raises it, and it is never lowered. Everything below it set to yes changes every file and folder inside too, and the question shows their number first. The Changes tab takes the change back.

Details: `qhost help host-tui`, `qhost help host-admin`.
