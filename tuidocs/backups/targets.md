---
title: Backup targets
order: 1
keywords: [backups, restic, borg, target, key, sftp, s3, rest server, storage box, folder, check, remove]
screens: [backups/targets, title:title.bkshowkey, title:title.bkkeyshown]
---
# Backup targets

The first page of Backups. It lists the targets the backups go to with restic or borg: a folder on this host or an extra disk, an SFTP server such as a Storage Box, an S3 bucket or a restic REST server. Each row shows the name, the kind, the tool, the repository without credentials and how this host logs in.

The list is the file `/etc/qhost/backup.json` and holds no secret. The key of the backups and the access to a target are encrypted on this host with systemd-creds below `/etc/credstore.encrypted` and never written in plain text. Reading the list needs root or the group qhost; every change runs with sudo. The tool of each target must be installed: `sudo qhost software install restic --confirm`, or `borg` instead of `restic`.

- {new} sets up a target in three steps; the key is shown once. See "Set up a backup target".
- {bkcheck} checks the marked target as root: the free space of a folder or an SFTP server, and whether the repository opens with its key. The output appears while it runs, and its last lines in the result.
- {bkshowkey} shows the key of the marked target again. sudo asks for your password, then the key stays on the screen until you close the message. The journal and the action log record only that it was shown.
- {delete} removes the marked target from this host: its encrypted key and access are deleted. The repository at the target stays with its backups, and from then on only the key you saved opens it.
- {reload} reads the list again.

Backups of a stack before an update are a setting of Deployment, not a target here.

Details: `qhost help host-admin`, `qhost backup target --help`.
