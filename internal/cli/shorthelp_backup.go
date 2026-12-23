package cli

// backupShortHelp is the short form of the commands about the backups of the host.
var backupShortHelp = map[string]string{
	"backup": `The backups of the host go with restic to targets off the host: a folder or an extra disk, SFTP, S3 or a restic REST server.

- The list of the targets holds no secret: /etc/qhost/backup.json, readable by the group qhost.
- The key of the backups and the access are encrypted with systemd-creds below /etc/credstore.encrypted, never in plain text.
- Setting up a target shows its key once and sets up nothing until you confirm that you saved it.
- enable, disable, run and settings lead the regular backup, which a timer of systemd runs; status and snapshots show its last run.
- The machine key of the vault is never in a backup: a restore brings the drop-in 20-vault-machine-key.conf back only while the key file exists on the host.
- browse lists the files of a snapshot and restore brings files and folders back, to their old place or into a folder. Each restore is a journal entry with the target, snapshot, paths and result ('qhost host journal').
- restore-stack brings a stack back: its data folders, volumes and database dumps, with a stop and start of the stack.
- Backups of a stack before an update are 'qhost stack backup'.

Example:
  qhost backup target list`,

	"backup target": `list reads the targets without sudo for an administrator in the group qhost. add, check, snapshots, show-key, keep-keys and remove run as root.

- Each change first shows the sentence and the exact commands and changes nothing without --confirm (exit code 2).
- Each run is a journal entry and reaches the action log, never with the key or the access.
- An agent cannot propose any of them. See 'qhost help host-admin'.

Example:
  sudo qhost backup target check offsite --confirm`,

	"backup target list": `list prints each target with its kind, the repository without credentials, how it logs in and the files of its encrypted key and access.

- A missing list means no target.

Example:
  qhost backup target list`,

	"backup target add": `add sets up a target: local path=, sftp host= user= auth=key|password path= [port=], s3 endpoint= bucket= [path=], rest url= [user=].

- A secret is never an argument: --ssh-key-file names the private key of sftp with auth=key, passwords and S3 keys are asked for at the terminal.
- It shows a new key once; type its last group to confirm that you saved it, or nothing is set up.
- It encrypts the key and the access, runs restic init and adds the target to the list.
- The key is also encrypted for each control station that keeps the backup keys of this host; the sentence names them.
- --existing uses a repository qhost made before, for example on a lost host: it asks for its key, opens it, creates nothing and lists its snapshots. The regular backup stays as it is.

Example:
  sudo qhost backup target add disk local path=/srv/backup --confirm`,

	"backup target check": `check shows the free space where the target has one (a folder, SFTP) and opens the repository with restic and the key.

- The output appears while it runs. It changes nothing.

Example:
  sudo qhost backup target check offsite --confirm`,

	"backup target snapshots": `snapshots opens the repository of a target with its key and lists the snapshots of every host that saves there, newest first.

- It works for every target, also while the regular backup is off. It changes nothing. An agent cannot run it.
- browse and restore take the IDs it lists.

Example:
  sudo qhost backup target snapshots offsite --confirm`,

	"backup target show-key": `show-key decrypts the key of the backups of a target and shows it in the field key of the report.

- The journal and the action log record that it was shown, never the key. An agent cannot run it.

Example:
  sudo qhost backup target show-key offsite --confirm`,

	"backup target keep-keys": `keep-keys encrypts the key of every target for every control station that keeps the backup keys of this host, so that only that station reads it.

- Run it once after coupling a station to a host that has targets already; a target set up later is covered by itself.
- The station fetches the keys and shows them with 'sudo qhost control backup-keys' when this host is lost.
- A copy for a station that no longer keeps the keys is removed. For a station coupled without keeping them, remove it and invite it again.
- No key is shown or logged. An agent cannot run it.

Example:
  sudo qhost backup target keep-keys --confirm`,

	"backup target remove": `remove deletes the encrypted key and access of a target and takes it off the list.

- The repository at the target stays; only the key you saved opens it. It cannot be undone.
- The copies of the key for control stations go too; a station that fetched the key keeps it.

Example:
  sudo qhost backup target remove offsite --confirm`,

	"backup enable": `enable switches the regular backup on to a target, at the backup place of the schedule.

- It writes a service and a timer of systemd; the system runs restic, not qhost.
- The run reads every file, writes only its cache, its result and, for a folder on the host, the folder of the target, and reaches only the target.
- It saves /etc, /home, /root, /srv, /opt, /usr/local without the files of qhost, the crontabs, the Docker volumes, the state of qhost, the key files of the control stations, the package list and a description of the host. status lists the scope.

Example:
  sudo qhost backup enable offsite --confirm`,

	"backup disable": `disable stops the timer of the regular backup and deletes the timer and the service.

- A running backup still ends. Settings, targets and snapshots stay.

Example:
  sudo qhost backup disable --confirm`,

	"backup run": `run starts the regular backup now, out of its place, in the background.

- It waits for its turn among the heavy tasks of the host like a backup at its place.

Example:
  sudo qhost backup run --confirm`,

	"backup settings": `settings changes what the regular backup saves and leaves out and how many snapshots it keeps.

- --include and --exclude are repeatable; a given list replaces the one before.
- --keep-daily, --keep-weekly and --keep-monthly start at 7, 4 and 12.

Example:
  sudo qhost backup settings --exclude '/home/*/Downloads' --confirm`,

	"backup dumps": `dumps lets every deploy service dump the databases of its stacks now, while they run.

- It knows PostgreSQL, MariaDB, MySQL, MongoDB and Redis by the image and runs their dump tool in the container.
- The password comes from the environment of the container, never from an argument; the last dump of each database stays in the state of the deploy service.
- The regular backup runs it as root before each run; a failed dump does not stop the backup.
- A stack with another database sets backup.database (command or stop) in its settings; the dump then covers it too.
- --last shows, without sudo and without running anything, how each stack is saved (dump, command, stop or files), the state of the last run and its downtime.

Examples:
  sudo qhost backup dumps
  qhost backup dumps --last`,

	"backup describe": `describe writes a description of this host into the running backup; the service of the regular backup starts it, not a person.

- It names the system, hardware, size and load, software, accounts, network, firewall and the setup of qhost, so you can compare a new server before a restore.
- It never holds passwords, keys, tokens or the content of units, crontabs and .env files.
- A value that cannot be read is named in unavailable; the backup goes on either way.

Example:
  sudo qhost backup run --confirm`,

	"backup compare": `compare shows how a snapshot of a target fits this server and what a restore would do with each part; it changes nothing.

- It compares what the old host needed (peaks of memory and CPU, size of the data), not the size of the old server, with what this server has.
- Each finding is possible-conflict or info, with what could happen and what you can do. No finding stops a restore.
- The plan names for each part: take, merge, recreate or skip, why, and whether it is chosen. Parts that cannot work here are not chosen.
- A snapshot without a description, or with a damaged one, is compared with what it shows itself, and a sentence says what is missing.
- It reads the repository with the key of the target, so it needs sudo; find the snapshot with 'qhost backup snapshots'.

Example:
  sudo qhost backup compare offsite 3f9a1c2b`,

	"backup status": `status shows whether the regular backup is on, its target and schedule and the result of its last run.

- It reads through the host service, without sudo: when the last run ended, how long it took, size, new data, the failed step, the error and the stacks whose dump failed (last_dumps_failed).
- notice is missing, failed or stale while the backup is on; the Overview shows the same.

Example:
  qhost backup status`,

	"backup found": `found lists backups with restic or borg that exist but are not run by qhost, and changes nothing.

- It looks at systemd timers, cron, the crontab of root and the files of borgmatic and resticprofile, and shows tool, trigger, unit or file, repository without password, schedule and last run.
- No key, password file or environment file is opened, and links are not followed.
- It reads with your own rights: what only root may read is named as not readable without sudo.

Example:
  qhost backup found`,

	"backup adopt": `adopt takes over a backup with restic, resticprofile, borg or borgmatic that 'sudo qhost backup found' lists, by its id, as the regular backup.

- Give the name of the new target and its repository like 'backup target add'; the target gets the tool of the backup. The key (for borg the passphrase) the repository has used so far and any access are asked for at the terminal.
- restic or borg opens the repository with the key first; if it fails, nothing else changes. borg takes only a repository with its key inside (repokey).
- It switches the regular backup on to the target and switches off the old start: a timer is disabled, a cron line commented out behind a mark of qhost. Files of borgmatic and resticprofile stay.
- With borg, the retention and the lists of qhost touch only its own archives, qhost-*. 'sudo qhost host undo' gives the backup back to its old start.

Example:
  sudo qhost backup adopt 1a2b3c4d5e6f old local path=/srv/restic-repo --confirm`,

	"backup snapshots": `snapshots lists the snapshots of the regular backup, newest first.

- Only the backup unit can open the repository, so the list is the one the last run saved; a warning says why a run could not refresh it.

Example:
  qhost backup snapshots`,

	"backup browse": `browse lists the files of a snapshot of a target as root.

- restic or borg opens the repository with the key; the files print while it runs. It changes nothing.
- The snapshot is the ID that 'qhost backup snapshots' lists (for borg the name of the archive).
- The path is absolute and clean; without one it lists everything. restic from 0.17 lists one level of folders, borg everything below the path.
- An agent cannot run it.

Example:
  sudo qhost backup browse offsite 1a2b3c4d /etc --confirm`,

	"backup restore-packages": `restore-packages sets up the foreign package sources of the old server with their keys, then installs the packages chosen there that are missing.

- Without --confirm it lists every entry with its state and whether it is taken over, and changes nothing (exit code 2); --skip and --add change the choice.
- What is here is never replaced and no package is removed. Packages that no source offers are named; kernels, drivers, the boot loader and packages of the provider are left out.
- Sources of another distribution or release, and packages of the software recipes, are left out unless named with --add.
- Each entry ends as applied, present or skipped with the reason. It cannot be undone. An agent cannot run it.

Example:
  sudo qhost backup restore-packages offsite 1a2b3c4d --confirm`,

	"backup restore-recipes": `restore-recipes installs the software recipes of the old server with their settings and gives Docker its old daemon.json.

- Without --confirm it lists every entry with its state and whether it is taken over, and changes nothing (exit code 2); --skip and --add change the choice.
- A recipe or a daemon.json that is here is never replaced; Docker comes first and takes the old file only before it holds containers or volumes.
- A data-root in that file moves images, containers and volumes there; the list shows it. Secrets of settings are not in the backup.
- Each entry ends as applied, present or skipped with the reason. Each installed recipe has its own journal entry to undo. An agent cannot run it.

Example:
  sudo qhost backup restore-recipes offsite 1a2b3c4d --confirm`,

	"backup restore-accounts": `restore-accounts creates the accounts and groups of the old server that are missing here, with their old numbers and passwords.

- Without --confirm it lists every entry with its number, groups and rights and whether it is taken over, and changes nothing (exit code 2); --skip and --add change the choice.
- An account that was an administrator there becomes one here only through a group of the same name; the list says ADMINISTRATOR RIGHTS.
- An account or group that is here stays as it is. A number that is taken here is replaced by a free one, and qhost keeps the old and the new number for the files.
- Old SSH keys are left out unless you name them, for example with --add keys:anna. The administrator of the first setup and root are never changed.
- Each entry ends as applied, present or skipped with the reason. An agent cannot run it.

Example:
  sudo qhost backup restore-accounts offsite 1a2b3c4d --confirm`,
	"backup restore-data": `restore-data brings the files of /home, /srv, /opt, /usr/local and, on your choice, /root back from a snapshot.
Restore the accounts first, so every file gets the right owner. Only what is missing is added.

- Without --confirm it lists every folder and file with its size and changes nothing (exit code 2); --skip and --add change the choice.
- A file that differs here stays and is named; only unchanged files of /etc/skel in a home are replaced.
- A file whose old owner is not here, or whose number is taken here, goes to root, closed to others.
- authorized_keys and the home of the administrator of the first setup never come. An agent cannot run it.

Example:
  sudo qhost backup restore-data offsite 1a2b3c4d --add /root/.ssh --confirm`,
	"backup restore-services": `restore-services brings the jobs, own systemd units, kernel values, time zone, host lines and crontabs of the old server back from a snapshot.
Restore accounts and data first, so units find their programs and crontabs their owners.

- Without --confirm it lists every entry and what stays out, and changes nothing (exit code 2); --skip and --add change the choice.
- Left out by default: sudo rules (admin rights), WireGuard (the old server must be off), the host name, settings of packaged services such as /etc/nginx, own certificate authorities (trust anchors), and the crontabs of root and of the administrator of the first setup.
- A file that differs here stays and is named, unless its package still has it unchanged. Firewall and SSH are not part of it. An agent cannot run it.

Example:
  sudo qhost backup restore-services offsite 1a2b3c4d --add /etc/nginx --confirm`,
	"backup restore-qhost": `restore-qhost brings the state, the vault and the configuration of qhost of the old server back from a snapshot.
What this server has of them is REPLACED and kept below /var/lib/qhost-host/replaced; the list names it first.

- Without --confirm it lists every entry and what stays out, and changes nothing (exit code 2); --skip and --add change the choice.
- It asks for the passphrase of the old vault without echo, or with --recovery-key for its recovery key. A wrong one changes nothing.
- The host service stops only for the exchange. If anything fails, the previous state comes back and the service runs with it.
- Backup targets of this server stay, and the regular backup stays off until you switch it on. An agent cannot run it.

Example:
  sudo qhost backup restore-qhost offsite 1a2b3c4d --confirm`,
	"backup restore-deploy": `restore-deploy sets up the deploy services of the old server and binds their sources, with every stack stopped.
Restore the accounts, the data and Docker first.

- Without --confirm it lists every engine and source, and changes nothing (exit code 2); --skip and --add change the choice.
- Channels, credentials, deploy keys and settings come back; what is here and differs stays and is named.
- The history of runs and the rights of agents and control stations are not taken over. An agent cannot run it.

Example:
  sudo qhost backup restore-deploy offsite 1a2b3c4d --confirm`,
	"backup restore-stacks": `restore-stacks brings the data of all stopped stacks back from a snapshot and starts them, one after the other.
Bind the sources with restore-deploy first.

- Without --confirm it lists every stack and changes nothing (exit code 2); --skip and --add change the choice.
- A stack that runs here is left out unless you name it with --add: its data would be REPLACED.
- A stack that fails stays stopped and is named; the others go on. An agent cannot run it.

Example:
  sudo qhost backup restore-stacks offsite 1a2b3c4d --skip stack:system/shop --confirm`,
	"backup restore-firewall": `restore-firewall opens the ports of the old server in the firewall of this one, whatever firewall each has. Run it last.

- Without --confirm it lists every port and every rule that does not come along, and changes nothing (exit code 2). --skip and --add change the choice.
- Rules that are here stay, and SSH of this server stays open. The SSH port of the old server is left out unless you name it.
- All ports are one change: log in anew and run 'sudo qhost host confirm <id>', or it is taken back after 10 minutes (--revert-after). An agent cannot run it.

Example:
  sudo qhost backup restore-firewall offsite 1a2b3c4d --skip 8080/tcp --confirm`,
	"backup restore-ssh": `restore-ssh takes the SSH keys and SSH settings of the old server over. Run it after the other steps.

- Without --confirm it lists the keys with their fingerprints and each setting with what becomes of it, and changes nothing (exit code 2). --skip and --add change the choice.
- The keys come by default. Leave them out with --skip host-keys unless the old server is off and no attacker had access to it.
- What this server sets itself stays, above all its hardening and its port. A setting that could lock somebody out is only listed.
- All of it is one change: log in anew and run 'sudo qhost host confirm <id>', or it is taken back after 10 minutes (--revert-after). An agent cannot run it.

Example:
  sudo qhost backup restore-ssh offsite 1a2b3c4d --skip setting:LogLevel --confirm`,
	"backup restore-stations": `restore-stations couples the control stations of the old server to this one.

- Without --confirm it lists each station with name, rights and fingerprint and each line that is left out, and changes nothing (exit code 2). --skip and --add change the choice.
- Only lines exactly as qhost writes them come. Open invitations are left out, and permissions to run actions do not come along.
- Take the SSH keys of the server over with restore-ssh too, else each station warns about another host key.
- It can be undone with 'sudo qhost host undo <id>'. An agent cannot run it.

Example:
  sudo qhost backup restore-stations offsite 1a2b3c4d --confirm`,
	"backup restore-host": `restore-host shows how far the restore of a whole host is and what comes next. The progress survives an abort, a restart and a new login.

The way on a fresh server, after 'sudo qhost setup':

  1. target: sudo qhost backup target add <t> <kind> ... --existing --confirm
  2. snapshot: sudo qhost backup restore-host start <t> <s>
  3. compare: sudo qhost backup compare <t> <s>
  4. old-server-off: switch the old server off
  5. packages, 6. recipes, 7. accounts, 8. data, 9. services, 10. qhost, 11. deploy, 12. stacks, 13. firewall, 14. ssh, 15. stations: sudo qhost backup restore-<step> <t> <s>
  16. backup: sudo qhost backup enable <t> --confirm
  17. doctor: sudo qhost doctor
  18. reboot: restart the server and look again

- Steps 5 to 15 list their entries first. Choose with --skip and --add, then run them again with --confirm.
- Confirm firewall and ssh from a new login in time, or they are taken back.
- Nothing is locked: 'restore-host skip <step>' leaves a step out, and its command does it later. A step that fails holds back no other.
- Mark compare, old-server-off and doctor with 'restore-host done <step>'. An agent cannot run it.

Example:
  sudo qhost backup restore-host`,
	"backup restore-host start": `start notes the target and the snapshot this server is restored from and shows the steps. It restores nothing.

- The same snapshot again keeps the progress. For another one discard the progress first.

Example:
  sudo qhost backup restore-host start offsite 1a2b3c4d`,
	"backup restore-host skip": `skip leaves out steps of the guided restore. The command of a step does it later.

Example:
  sudo qhost backup restore-host skip recipes stations`,
	"backup restore-host done": `done marks compare, old-server-off, doctor or reboot as done. Every other step is done once its command ran with --confirm.

- 'done compare --skip <part> --add <part>' keeps your choice in the plan. The interface presets the later steps with it.

Example:
  sudo qhost backup restore-host done old-server-off`,
	"backup restore-host discard": `discard deletes the progress of the guided restore, also one that is damaged or comes from another server. What was restored stays.

Example:
  sudo qhost backup restore-host discard --confirm`,
	"backup restore": `restore brings files and folders of a snapshot back, to their old place or into a folder.

- Paths are absolute and clean, without a wildcard. With --to <folder> each lands below it with its full path.
- The whole selection is extracted into a private folder and read again against the repository first; only then is it copied over what exists, with owner and mode.
- A snapshot from another server (its /etc/machine-id is not the one of this host, or it has none; the host name does not count) never brings back to their old place the parts of /etc that depend on the old server, such as fstab, network, machine-id, cloud, boot and accounts. They are named with their reason, one named by itself is refused, and with --to <folder> they always come back.
- The sentence names every path that is overwritten; without --confirm nothing happens (exit code 2). Overwritten files are not kept; it cannot be undone.
- An agent cannot run it.

Examples:
  sudo qhost backup restore offsite 1a2b3c4d /etc/hosts --confirm
  sudo qhost backup restore offsite 1a2b3c4d /srv/app --to /srv/restored --confirm`,

	"backup restore-stack": `restore-stack brings a stack back from a snapshot of a target, into the engine it is bound to here.

- The deploy service names the data folders, the volumes and the databases of the stack; the sentence lists them all.
- Everything is extracted into a private folder and checked first; only then does the stack stop and its folders and volumes get the content of the snapshot.
- Each database the deploy service knows by its image gets its dump loaded, with the credentials of its container. A stack with its own command or a short stop has no dump. Anonymous volumes are not restored; a database in one comes back through its dump.
- On a host where the stack has no containers or lacks a volume, they are created first without a start, so it never runs without its data. Bind its folder with 'qhost source add --stopped' before.
- The stack starts and is checked at the end, one that was never deployed with its first run; if a step after the stop fails, it stays stopped.
- A stack of a rootless engine also comes back on another host: every owner gets the number it has in the range of the engine here. What cannot move is named before the stack stops, and nothing is changed. --engine chooses the engine when several have the stack.
- The replaced data is not kept; it cannot be undone. An agent cannot run it.

Examples:
  sudo qhost backup restore-stack offsite 1a2b3c4d shop --confirm
  sudo qhost backup restore-stack offsite 1a2b3c4d shop --engine rootless:alice --confirm`,

	"backup export": `export writes a snapshot, or a folder of it, as a tar or zip archive file on this host.

- The suffix of the file chooses the format: .tar or .zip. borg writes tar only; qhost makes the zip from its stream (hard links become symbolic links, zip keeps no owners).
- The file is new: mode 0600, owned by the user behind sudo, put under its name only when complete. An existing file is never overwritten and no link is followed.
- The archive holds the secrets of the host in plain (keys, passwords, tokens). Keep it private and delete it when it is no longer needed.
- Without --confirm nothing happens (exit code 2). An agent cannot run it.

Examples:
  sudo qhost backup export offsite 1a2b3c4d /srv/exports/host.tar --confirm
  sudo qhost backup export offsite 1a2b3c4d /srv/exports/app.zip --path /srv/app --confirm`,

	"backup archive": `archive checks an archive file (tar or zip) and lists what it holds, without unpacking it.

- It shows path, kind, size, mode and owner of each entry, and refuses what an import would refuse: a name with .., a device, a pipe, a compressed archive, too many entries or more data than fits on the disk.
- With paths, it also says which of them the archive does not hold.
- It needs no root, only the right to read the file.

Example:
  qhost backup archive /srv/exports/host.tar /etc/hosts`,

	"backup import": `import brings files and folders of an archive file (tar or zip) back, to their old place or into a folder.

- Look at the archive with 'qhost backup archive' first; name the paths as it lists them. With --to <folder> each lands below it with its full path; the path / takes the whole archive into the folder.
- The archive is not trusted: it is checked, then unpacked into a private folder (0700, root), where nothing may lie outside it. setuid and setgid bits are dropped. Only then is it copied over what exists.
- An archive from another server (its /etc/machine-id is not the one of this host, or it has none) never brings back to their old place the parts of /etc that depend on the old server. They are named with their reason, one named by itself is refused, and with --to <folder> they always come back.
- A tar archive keeps owner and mode; a zip archive has no owners, so its files belong to root.
- The sentence names every path that is overwritten; without --confirm nothing happens (exit code 2). Overwritten files are not kept. An agent cannot run it.

Examples:
  sudo qhost backup import /srv/exports/host.tar /etc/hosts --confirm
  sudo qhost backup import /srv/exports/host.zip / --to /srv/restored --confirm`,

	"backup import-stack": `import-stack brings a stack back from an archive file (tar or zip), into the engine it is bound to here.

- It works like restore-stack: the deploy service names the folders, volumes and databases, the archive is checked and unpacked into a private folder first, and only then does the stack stop and get its data and dumps back. What a fresh host lacks of the stack is created first, without a start.
- The archive must hold those paths with their full paths, as an export of a whole snapshot does.
- For a stack of a rootless engine it must be a tar of a whole snapshot, also from another host: it records the range of the old engine, and every owner gets its number in the range here.
- If a step after the stop fails, the stack stays stopped. The replaced data is not kept. An agent cannot run it.

Example:
  sudo qhost backup import-stack /srv/exports/host.tar shop --confirm`,
}
