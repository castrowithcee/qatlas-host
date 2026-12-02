---
title: Choose unclear files
order: 4
keywords: [unclear files, first commit, secrets, choose]
screens: [title:title.include]
---
# Choose unclear files

A folder of files gets a first commit of the files its stacks need. Unclear files, which a stack mounts writable or names as a secrets file, stay out unless you choose them, because data or a secret may be in them. A file no stack refers to, such as a README, can be chosen as well. The form lists each one with its reason.

- {toggle} ticks or unticks the file under the cursor. Ticked files go into the first commit.
- {up} and {down} move between the files.
- {save} takes the choice.
- {back} discards the form, after a question.

Saving plans the folder again with your choice, and the questions then show the new list. A chosen file with secret content is still checked before anything is pushed.

Details: `qhost help sources`
