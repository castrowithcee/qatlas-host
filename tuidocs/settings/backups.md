---
title: Backups
order: 6
keywords: [backups, host, switch off, switch on, rollback, automatic]
screens: ["deployment/backups", "title:title.hostbackups"]
---
# Backups

This page shows the switch of the host for the automatic backups: on, off, or the file cannot be used.

- {edit} asks to switch the backups of the host off, or on again when they are off. The question names what no longer happens. {yes} confirms, {no} cancels. A change needs root, so a further question follows when you are not root.
- {reload} reads the switch again.

While the backups of the host are on, a stack can switch its own backups off in its Backup form.
Off stops the backup before a run for all stacks on this host, and a rollback then restores only the commit. A backup you create yourself and a restore still work.
A file that cannot be used is shown as a problem and left as it is. {edit} is then not offered. Fix the file or move it aside.

Details: `qhost help backups`, `man qhost-stack-backup-host`.
