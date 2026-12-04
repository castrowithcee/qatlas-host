---
title: Lock a user
order: 5
keywords: [lock user, sessions, processes]
screens: ["title:title.lockuser"]
---
# Lock a user

The form appears when the marked user has running processes. It asks what happens to them.

- Keep them open: the default. The lock stops new logins; running sessions stay open until they end.
- End them: after the lock, all processes of the user are ended, first by logout, then with SIGTERM. This cannot be undone. A user with a deploy instance, linger or a container engine of their own is refused.
- {left} and {right} step through the choice.
- {save} leads to the question with the commands. {yes} runs it with sudo and {no} drops it.
- {back} discards the form.

Ending the processes is its own entry in the Changes tab, and the lock stays undoable.

Details: `qhost help host-tui`, `man qhost-host-user`.
