---
title: Groups
order: 5
keywords: [groups, members, sudo, docker, rename, delete]
screens: [host/groups]
---
# Groups

The list shows the local groups with GID and members.

- {up} and {down} mark a group, {search} filters the list by name.
- {new} opens the form for a new group.
- {enter} or {edit} opens the members of the marked group.
- {rename} opens the form that renames it.
- {delete} asks to delete it. The question comes with the commands, and {yes} runs them with sudo.
- {reload} reads the groups again.

A group that is the primary group of a user cannot be deleted, and the message names the users.
Members of the admin group (sudo, or wheel on RHEL) gain access to Qatlas Host, and members of docker use Docker, which is practically root.

Details: `qhost help host-tui`, `man qhost-host-groups`.
