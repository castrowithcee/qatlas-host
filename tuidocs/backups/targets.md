---
title: Backup targets
order: 1
keywords: [backups, restic, borg, target, key, keep keys, control station, sftp, s3, rest server, storage box, folder, check, snapshots, existing repository, remove]
screens: [backups/targets, title:title.bksnapshots, title:title.bkshowkey, title:title.bkkeyshown]
---
# Backup targets

The first page of Backups. It lists the targets the backups go to with restic or borg: a folder on this host or an extra disk, an SFTP server such as a Storage Box, an S3 bucket or a restic REST server. Each row shows the name, the kind, the tool, the repository without credentials, how this host logs in and which control stations keep the key of the target.

The list is the file `/etc/qhost/backup.json` and holds no secret. The key of the backups and the access to a target are encrypted on this host with systemd-creds below `/etc/credstore.encrypted` and never written in plain text. Reading the list needs root or the group qhost; every change runs with sudo. The tool of each target must be installed: `sudo qhost software install restic --confirm`, or `borg` instead of `restic`.

- {new} sets up a target in three steps; the key is shown once. It can also use a repository that exists, with its key. See "Set up a backup target".
- {bkcheck} checks the marked target as root: the free space of a folder or an SFTP server, and whether the repository opens with its key. The output appears while it runs, and its last lines in the result.
- {bksnapshots} reads the snapshots of every host in the repository of the marked target, after the sudo password, and shows them on the page Regular backup, where you browse and restore them. It works for every target, also while the regular backup is off.
- {bkshowkey} shows the key of the marked target again. sudo asks for your password, then the key stays on the screen until you close the message. The journal and the action log record only that it was shown.
- {bkkeepkeys} appears while a control station that keeps the backup keys of this host has no copy of some key yet, for example for a target set up before that station was paired. It encrypts the keys of all targets for every such station, after the sudo password. Each key is decrypted for a moment and encrypted again so that only that station can read it. The page then says "open for" and the ids of the stations in the column Keys kept by, and a note above the list. The result shows a warning if a key could not be kept.
- {delete} removes the marked target from this host: its encrypted key and access are deleted. The repository at the target stays with its backups, and from then on only the key you saved opens it.
- {reload} reads the list again.

A control station keeps the key of a target only if it was invited with "Keep the backup keys" (the default), see Pairing. Then it fetches its copy within a few minutes and, after the host is lost, shows the key with sudo under Control. The column shows "kept by" and the ids, "open for" while a copy is missing, or "no station keeps it". It shows "-" while the stations or the file cannot be read, which needs the group qhost. Removing a target also removes its copies. Only the key is kept, never the address or access of the target.

Backups of a stack before an update are a setting of Deployment, not a target here.

Details: `qhost help host-admin`, `qhost backup target --help`.
