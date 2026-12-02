---
title: Delete a user
order: 4
keywords: [delete user, home, mail spool]
screens: ["title:title.deleteuser"]
---
# Delete a user

The form asks what happens to the home of the marked user.

- Keep the home and its files: the default.
- Delete the home and the mail spool: removes the home and all its files. The question names what else the home touches, such as a system path or the home of another user.
- {left} and {right} step through the choice.
- {save} leads to the red question with the commands. {yes} runs it with sudo and {no} drops it.
- {back} discards the form.

Only the delete that keeps the home can be undone later from the Changes tab. A user with running processes is not deleted.

Details: `qhost help host-tui`, `man qhost-host-user`.
