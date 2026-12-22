---
title: Backups
order: 12
keywords: [backups, restic, borg, target, regular backup, timer, snapshots, retention, restore, lost server, key]
screens: [backups]
---
# Backups

The main point for the backups of the host. It has three pages, as tabs under the main point:

- **Targets** lists where the backups go, each with restic or borg: a folder, an SFTP server, an S3 bucket or a restic REST server. See "Backup targets".
- **Regular backup** switches the backup of the host on to one target and shows its last run and its snapshots. See "Regular backup".
- **Restore a host** brings everything that fits from an old server back onto this one, step by step. See "Restore a host".

The tool of each target must be installed: `sudo qhost software install restic --confirm`, or `borg` instead of `restic`. Backups of a stack before an update are a setting of Deployment and not part of these pages.

Details: `qhost help host-admin`, `qhost backup --help`.
