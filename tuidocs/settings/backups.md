---
title: Backups
order: 6
keywords: [backups, host, switch off, switch on, rollback, automatic]
screens: ["settings/backups", "title:title.hostbackups"]
---
# Backups

This tab shows the switch of the host for the automatic backups: on, off, or the file cannot be used. On means that before a run that changes a stack, its data is saved. Off stops that for all stacks on this host. No run saves data first then, and a rollback restores only the commit. A backup you create yourself and a restore still work. A stack can also switch its own backups off in its Backup form.

- {edit} asks to switch the backups of the host off, or on again when they are off. The question names what no longer happens. {yes} confirms, {no} cancels. A change needs root, so a further question follows when you are not root.
- A change applies without a restart of the deploy services, which read the switch afresh.
- A file that cannot be used is shown as a problem and left as it is. The key is then not offered. Fix the file or move it aside.

{reload} reads the switch again.
