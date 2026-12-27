---
title: Backup of a stack
order: 3
keywords: [backup, default, volumes, data directories, command]
screens: ["title:title.backup", "title:title.backuppaths", "title:title.backupcommand"]
---
# Backup of a stack

This form sets what is saved in a backup of the stack and how long backups are kept. Saving changes only the backup. The backup acts on the next update, the setting for another database on the next regular backup.

- The form is a page of the stack detail and reads the settings each time it opens. Its fields show at once, {down} or a click leads into it, and {backupform} opens it with the focus in it.
- {next} and {prev} move between the fields.
- Backups for this stack: on or off. Off stops the automatic backups of this stack before a run. A backup you create yourself still works.
- Data directories: folders below the stack folder that are saved. A list, {enter} on the field opens its editor.
- Volumes: named volumes of the compose files. {toggle} ticks one. A mark (!) says it is saved but no longer in the compose files.
- Command: program and arguments, run on the host without a shell. The first entry is the program. A list.
- Other database: how the regular backup saves the data of a database Qatlas Host does not know by its image. Qatlas Host dumps PostgreSQL, MariaDB, MySQL, MongoDB and Redis by itself while the stack runs, so this is for any other. none saves the files as they are. own command runs the command above on the host while the stack runs and saves its output; it needs a command. short stop stops the stack during each regular backup, copies its data and starts it again; the stack is down for that time, which the stack page shows after the first run. It acts on the next regular backup.
- Keep (number): the newest backups kept, at least 1. Maximum age (days): older backups are removed, at least 1.
- {save} checks the values and opens a question that lists only the changed fields with old and new value. A save without a change is refused.
- {yes} commits the new settings in the stack folder and pushes where the folder has a remote. {no} or {enter} cancels.
- {back} discards the changes and leads to the sub-tab line. With changes it asks first, as does a change of page or area.
- In an editor, {new} adds an entry, {edit} changes the one under the cursor, {delete} removes it and {back} closes the editor. In the command, {moveup} and {movedown} move the entry. {save} applies an entry and {back} discards it.

A stack without a backup setting starts with the default filled in, marked by a note above the fields. Saving stores it as the stack's own setting.
The Backup section of the stack shows where its backup comes from, how its data is saved consistently (a dump of the database found by its image, its own command, a short stop, or its files as they are) and what the last run did: saved, skipped when the container did not run, or failed with the cause. The switch for the whole host is in Deployment > Backups.

Details: `qhost help backups`, `qhost help stack-settings`
