---
title: Stack detail
order: 3
keywords: [stack detail, versions, backups, secrets, webhooks, grants, update rules]
screens: [detail]
---
# Stack detail

The detail is the view of one stack, not an area. It shows the stack you chose in Stacks with {enter}, or in Containers and Runs with {stackdetail}: its mode, state and findings, then one panel each for Image versions, Containers, Changelog, Secrets, Webhooks, Grants, Backups, Size, Last runs and Functions. Marks for a stopped stack, missing data directories, a failure, a repair, an observation (time left, end, versions from and to, and what a failure does) and skipped versions appear above the panels while they apply.

Scroll with {up}, {down}, {pageup}, {pagedown}, {first} and {last}. The Size panel shows the last measurement of the data folders, volumes and images, the expected backup, the free space where backups are kept and when it was measured, and warns when that space is below the expected backup. It appears once the service has measured the stack. {reload} reads everything again. {back} returns to the area you opened it from.

These keys open a form, a list or a question. Nothing changes before its answer:

- {edit} sets the update rules.
- {backupform} sets the backup.
- {composeform} sets the compose files.
- {checkform} sets the check.
- {removesettings} removes all settings of the stack.
- {datadirs} creates the missing data directories. It works only while the panel lists some.
- {new} sets a secret and {delete} deletes one.
- {restore} restores an older backup.
- {rollback} goes back to the state before the last update. It needs a successful update run.
- {promote} takes over the versions of another stack.
- {hookadd} and {hookremove} manage webhooks. They work once a webhook receiver is set up.
- {grantadd} and {grantremove} manage grants.
- {containerlogs} opens the log of the containers and {files} the files of the stack folder.
