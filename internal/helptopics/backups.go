package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(100, helptopics.Topic{Name: "backups", Short: "Backing up and restoring the data of a stack", Text: backupsShort, Full: backupsTopic})
}

const backupsTopic = `A backup before an update saves the data of one stack while the stack is stopped, so the copy is consistent. What is saved is listed in the backup section of the stack settings (see qhost help stack-settings); a stack without that section has the default backup, see Default below. Backups are kept in the service's state directory under backups/<stack>/<backup>, readable by the service user only.

Commands (list runs without sudo for an administrator in the group qhost, the rest needs sudo; the service must run):
- qhost stack backup create <stack>: stop the stack if it runs, save every listed data directory and volume, run the backup command, start the stack again, then remove backups beyond the retention limits
- qhost stack backup list <stack>: the backups of a stack, newest first, with time, deployed commit, size and number of parts
- qhost stack backup restore <stack> <backup> [--yes]: replace the data with the content of one backup; the stack is stopped and started again if it ran
- qhost stack size [<stack>] [--measure]: the sizes of data/, volumes and images of a stack and the space for its backup (see Sizes below)
- qhost stack rollback <stack> <run> --restore-data|--keep-data [--yes]: set the stack back to the image versions before an update run and, with --restore-data, restore the backup that update made (see Return below)

How it works:
- A data directory or volume is packed into a tar archive with owners and permissions by a short-lived helper container without network. The helper image is set with qhost deploy-service run --backup-image; it needs sh, find, rm and a tar that knows --numeric-owner.
- backup.command runs on the host, not in a container, as a program in the search path or an absolute path, in the stack folder and without a shell; its standard output is saved as command.out in the backup. A relative path such as ./dump.sh is refused.
- The backup records the stack, the time, the commit deployed at that time, the image versions and the user namespace of the engine it was made in (the ID mapping, read in the helper container).
- A backup belongs to the engine it was made in, because the owners in its archives are relative to the user namespace. A deploy service for a rootless engine keeps its own backups in its own state directory and pulls the helper image into its own engine on first use; set --backup-image for it in a drop-in if the image is not to come from the registry.
- A failed backup is removed and a stack that ran is started again.
- A backup and a deployment of the same stack never run at the same time.
- Every deployment run of a stack that has a backup (a backup section or the default) makes a backup after it stopped the stack; when the run is rolled back, that backup is restored, and without a backup the rollback sets back only the folder of the stack. These backups count for retention like any other.

Databases:
- A data directory of a running database is often not restorable. Before each regular backup of the host, qhost dumps every database it knows by the image of the container (PostgreSQL, MariaDB, MySQL, MongoDB and Redis, in the official images, those of Bitnami and common images built on them), without stopping the stack. The dump tool runs inside the container with that container's own environment, which is where it finds the password; no password is an argument or reaches a log. The last dump of each database is kept in the folder dumps of the state of the deploy service, readable by that service only, and the regular backup saves it. A container that does not run is skipped, since its files rest. A failed dump does not stop the backup, which saves the files of that database as they are; qhost backup status and the event backup-failed name the stacks.
- backup.database in the backup section is for a database qhost does not know: none (default), command (run backup.command while the stack runs and save its output) or stop (stop the stack for a short while, copy its data and start it again; the stack is down meanwhile, shown as downtime_ms). command needs backup.command. The setting is ignored while backup.enabled is false. The backup form of the TUI sets it.
- qhost backup dumps --last shows without sudo, for every stack, how its data is saved (dump, command, stop or files), the state of the last run and its time. sudo qhost backup dumps runs the dumps now.

Default:
- A stack without a backup section, also one without stack settings, saves every data folder that exists in the stack folder (data/ and every bind-mounted folder that no compose file uses as configuration and git does not track) and every named volume of its compose files (the top-level volumes: without external), and keeps 3 backups. A stack with neither a data folder nor a named volume has no backup. A restore puts back every data folder of the backup. qhost stack check warns about a writable mounted single file (it is not saved, move it into a data folder) and about a data folder that backup.paths leaves out.
- backup.enabled: false in the stack settings switches the automatic backups of the stack off, also with a backup section; a section with only enabled is valid.
- sudo qhost stack backup host off switches the automatic backups of all stacks of all deploy services of the host off, and sudo qhost stack backup host on switches them on again; qhost stack backup host show prints the state. The switch is the file /etc/qhost-deploy/backup.json, read afresh without a restart; a file that cannot be used leaves backups on.
- qhost stack backup create and a restore run also while backups are off.
- qhost stack check names the default with its parts or the switch that stopped the backup, qhost stack settings shows backup_source and backup_saves, and qhost status shows backups on or off.

Sizes:
- The service measures the data folders, each named volume and each image of a stack at its first deploy, before the backup of a run and every six hours, and keeps the last result. The measurement reads at most a limited time and number of entries and follows no link; a part cut short shows as 'at least'. Images share layers, so their sum counts shared layers once per image.
- The expected size of the next backup is that of the last backup, else the sum of the parts the next backup saves (its settings or the default); a stack whose backups are off expects none. When the space free where backups are kept is below it, a run warns in its log before the backup, and qhost stack check and qhost stack size warn. Nothing is blocked: the backup runs anyway.
- qhost stack size shows the stored measurement; with --measure it measures that stack now. qhost source move and source add measure the stacks they take over and show the sizes in their result. The stack detail of the TUI shows the stored measurement and its time.

Retention:
- backup.retention.keep and backup.retention.max_age_days apply after each successful backup; a backup is kept only while it satisfies every limit that is set. The newest backup is never removed.

Restore:
- The backup id comes from qhost stack backup list; the newest is never chosen for you.
- At a terminal the command asks first (default no). Without a terminal, and with --agent, it refuses unless --yes is given.
- Every archive is read through before the first target is emptied. Each target is then emptied and unpacked inside the helper container, on the mounted path only.
- A backup that holds a data directory or volume the settings no longer list is refused as a whole.
- A restore in an engine with another user namespace is refused as a whole before the stack is stopped or anything is emptied, also when it is the rollback of a deployment run; the run then stops with a failed rollback and the stack stays stopped. There is no option to override it. A namespace that cannot be read counts as another one. A backup from before the namespace was recorded counts as made by the system engine: it restores there and is refused in a rootless engine.
- The command output is not restored; the settings have no restore command.
- A restore that fails after the first target was emptied leaves the stack stopped, because it would run on incomplete data.
- A volume must exist before it is backed up or restored; deploy the stack first. Only the backup of a deployment run leaves out a named volume that Docker does not have yet, because the run creates it, and names it in the log of the run; a rollback then restores the parts that were saved. A restore from the regular backup (qhost backup restore-stack) creates a missing volume itself.
- These backups stay on their host. The regular backup also moves a stack of a rootless engine to another host: qhost backup restore-stack and import-stack give every owner the number it has in the range of the engine there. qhost stack export and import move it in one file.

Return:
- qhost stack rollback takes the id of a successful or not-ready update run by qhost from qhost stack runs; an older run is fine. The image version variables that update changed go back to their value before it; other variables stay.
- Exactly one of --restore-data and --keep-data is required. --restore-data puts back the backup that update made, so everything written to the data since is lost; it is refused before anything changes when that backup is gone or the stack has no backup rules to save the current data first. --keep-data leaves the data, but the older version may not understand data a newer one migrated.
- At a terminal the command shows the versions and asks first (default no). Without a terminal, and with --agent, it refuses unless --yes is given.
- The return is a secured run of its own: it pulls the old versions first, and a failed pull fails the run before anything is stopped. Then it stops the stack, backs up the current data, commits the old versions to .env and pushes, restores the backup with --restore-data, then starts and checks. A failing run is rolled back with the backup of the current data and a revert commit for the folder of the stack, and the stack is not pinned.
- After a success, and after a return that ends not-ready, the stack is pinned, so the maintenance window, polling and webhooks do not move it on and no observation time begins; qhost stack unpin releases it. A pinned stack can be returned again.`
