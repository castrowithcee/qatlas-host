---
title: Regular backup
order: 3
keywords: [regular backup, take over, found backup, adopt, timer, systemd, restic, borg, snapshots, retention, schedule, run now, switch on, switch off, restore, vault, machine key]
screens: [backups/regular, title:title.bkenable, title:title.bkadopt, title:title.bkadoptkey]
---
# Regular backup

The second page of Backups. The panel shows whether the regular backup is switched on, its target with its tool, the time and the last run: when it ended, how long it took, how much it read and how much of that was new data. A run that failed shows the step that failed and the end of its error text. Below it the weekly check shows when it last ran, how much of the data it read and how many random files it restored intact; a failed check shows the step that failed and the end of its error text. Below that the list shows the snapshots the last run saw, newest first.

When it is on, systemd starts the tool of the target, restic or borg, as root at the backup place of the schedule. It runs in a sandbox that reads every file, writes only its cache, its result and, for a folder on the host, the folder of the target, and reaches only the target. It waits for its turn among the heavy tasks of the host, saves the scope, then removes old snapshots by the retention. qhost does not run the backup itself; it sets it up, reads the result and reports it. The scope is `/etc`, `/home`, `/root`, `/srv`, `/opt`, the Docker volumes and the state of qhost, plus the list of installed packages.

Before each backup one step runs qhost as root, outside the sandbox: every deploy service dumps the databases of its stacks while they run. It knows PostgreSQL, MariaDB, MySQL, MongoDB and Redis by the image of the container and runs the dump tool inside that container, with the password from the container's own environment, never on a command line or in a log. The last dump of each database is kept in the state folder of the deploy service, readable by that service only, and the backup saves that folder with the state of qhost. A stack with another database can choose its own backup command or a short stop in its backup form. A dump that fails does not stop the backup, which then saves the files of that database as they are, and the last run names the stacks concerned. Each stack page shows how its data is saved and what the last run did.

- {bkon} chooses a target and switches the backup on. Press it again to change the target. Each change asks with the exact commands before sudo runs them.
- {bkadopt} takes over a backup with restic or resticprofile that the page lists as found but not run by qhost. You choose it, name the new target, say where its repository is and type its key, which is never shown. After you confirm with the exact commands, qhost keeps the key encrypted, checks it against the repository, switches the regular backup on to it and switches off what started the old backup: a timer is disabled, a line of cron is commented out, not deleted. From then on the standard scope of qhost is saved into the repository; the snapshots in it stay. 'sudo qhost host undo' brings the old backup back and removes the target. Backups with borg or borgmatic cannot be taken over yet. It needs the regular backup of qhost to be off. Same on the command line: `sudo qhost backup adopt`.
- {bknow} starts a backup now, out of the schedule. It runs in the background; reload the page when it has ended.
- {bkoff} switches the backup off. Targets, snapshots and settings stay.

The Overview warns while the backup is on and no result exists, the last run failed or it is older than the schedule allows. A failed run also sends the event backup-failed at once, a good run backup-done with the collected ones. Once a week a second unit, the weekly check, runs at its own turn among the heavy tasks and never during a backup. It reads a share of the repository with `restic check` (5 percent at first; `borg check` reads all of it) and restores a few random files (5 at first) of the last snapshot (with borg, the last archive) into a private folder, compares them with the repository and deletes them. A failed check sends the event backup-check-failed at once. Scope, exceptions, retention (7 daily, 4 weekly, 12 monthly) and the size of the check (`--check-percent`, `--check-files`) change with `sudo qhost backup settings`.

Restoring: the snapshots are restored with the tool of the target and the key of the target. The machine key of the vault is never saved. If you restore `/etc` with the drop-in `20-vault-machine-key.conf` but without the key file, the host service does not start. Put the file back or remove the drop-in first.

Details: `qhost backup --help`, `qhost backup status`.
