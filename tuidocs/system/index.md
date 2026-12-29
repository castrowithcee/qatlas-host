---
title: Host
order: 9
keywords: [host, users, groups, folders, permissions, journal, updates, profiles]
screens: [host]
---
# Host

Host manages the host itself: its users and groups, the permissions of folders and the files below them. It works while the deploy service is not set up.

The tabs are Users, Groups, Folders, Proposals, Changes, Log, Updates, Control stations, Services and Profiles.

- {left} and {right} step through the tabs on the tab line, and {down} enters the page.
- {reload} reads again when reading failed. The reason stands in the area.
- {yes} runs the commands of a question with sudo, {no} drops the change.

A change is never made at once. A form or key first leads to a question that shows the exact commands.
Every change goes into a journal, which the Changes tab lists and takes back where possible.
Proposals of other administrators wait on the Proposals tab until you approve or reject them.

Details: `qhost help host-tui`, `qhost help host-admin`, `man qhost-host`.
