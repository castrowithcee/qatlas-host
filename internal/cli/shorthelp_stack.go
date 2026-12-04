package cli

// stackShortHelp is the short form of the commands under 'stack' that are not about updates or settings.
var stackShortHelp = map[string]string{
	"stack backup": `A backup saves the data directories and named volumes that the stack settings list, and the output of its backup command.

- The stack is stopped while it is saved and started again afterwards.
- Backups are kept under the state directory of the service, readable by the service user only.
- list needs no sudo for an administrator in the group qhost; create and restore need sudo.
- host switches the automatic backups of the whole host.

Example:
  qhost stack backup list shop`,

	"stack backup create": `create makes a backup of a stack now: it stops the stack if it runs, saves each listed data directory and volume, runs the backup command if the rules define one, and starts the stack again.

- It then removes the backups beyond the retention limits and waits until the backup is finished.
- A stack with a run in progress or local changes is refused. If anything fails the partial backup is removed and the stack is started again.
- With several engines that have the stack, --engine system or --engine rootless:<user> chooses one.
- Run it with sudo.

Example:
  sudo qhost stack backup create shop`,

	"stack backup list": `list shows the backups of a stack with creation time, deployed commit and its tag, size and number of parts.

- A directory of the store without valid metadata shows as incomplete.
- It runs without sudo for an administrator in the group qhost.
- With several engines that have the stack, --engine system or --engine rootless:<user> chooses one.

Example:
  qhost stack backup list shop`,

	"stack backup restore": `restore puts the data of one backup back: it stops the stack if it runs, empties each data directory and volume the backup holds, unpacks the backup into it and starts the stack again.

- The current data is overwritten. It needs the id of a backup from 'stack backup list'; the newest is never chosen for you.
- It asks first (default no); without a terminal it needs --yes, with --agent always.
- If it fails after the first target was emptied, the stack stays stopped. The output of the backup command is not restored.
- Run it with sudo.

Example:
  sudo qhost stack backup restore shop <backup>`,

	"stack backup host": `host switches the automatic backups of all stacks of the host on or off. They are on by default.

- Off means no automatic backup before a run, and a rollback then restores no data, only the commit.
- A backup you ask for with 'stack backup create' and a restore still work.
- The switch is the file /etc/qhost-deploy/backup.json; a change applies without a restart.
- off and on need sudo; show needs none.

Example:
  qhost stack backup host show`,

	"stack backup host off": `off switches the automatic backups of all stacks of the host off.

- It writes /etc/qhost-deploy/backup.json and needs sudo.
- A file that cannot be used (an unknown format number or damaged content) is never overwritten: fix or move it aside first.

Example:
  sudo qhost stack backup host off`,

	"stack backup host on": `on switches the automatic backups of all stacks of the host on again.

- It writes /etc/qhost-deploy/backup.json and needs sudo.
- A file that cannot be used (an unknown format number or damaged content) is never overwritten: fix or move it aside first.

Example:
  sudo qhost stack backup host on`,

	"stack backup host show": `show prints whether automatic backups are on or off for the host.

- It reads /etc/qhost-deploy/backup.json; a missing file means on.
- A file that cannot be used leaves them on and is named in the warning.

Example:
  qhost stack backup host show`,

	"stack changelog": `changelog lists the GitHub release notes between the current and the available version of each image version variable of a stack that has an update.

- Only the stored update check is used; refresh it with 'stack updates --refresh'. --version names the last version instead, --var one variable.
- The repository comes from update.changelog in the stack settings or else from the image label org.opencontainers.image.source.
- If no notes can be read, the row says why. A GitHub token may be stored as the credential github.com.
- It runs without sudo. Without root GitHub is asked at most every 15 minutes per stack; within that time the stored notes are shown with the time they were fetched, for up to 30 days. A grant for update.check lifts the wait.
- The notes are text from GitHub and not checked by qhost.

Example:
  qhost stack changelog shop`,

	"stack check": `check reports per stack whether deploy, update, rollback with data, backup and the redaction of secrets work with the stack's files, why not, and what a person would change.

- Without an argument every stack is checked. It then lists the findings about the files, each with severity, cause and fix.
- It reads the working copy as it is: it does not fetch and never changes a file. Secret values are never shown.
- The exit code is 1 when a finding is an error, 0 otherwise.
- It runs without sudo for an administrator in the group qhost.

Example:
  qhost stack check shop`,

	"stack deploy": `deploy starts a run of the stack at the commit the working copy has now; it does not fetch.

- It returns as soon as the run is started and prints its id; follow it with 'stack runs' and 'stack log <run>'.
- A stack with a run in progress, with local changes, that cannot be read or that is paused is refused.
- A run pulls the images first, backs up the data if the stack has backup rules, then starts and checks the new version. A failed step rolls the run back.
- A stack whose rollback fails stays stopped and paused until 'stack resume'. Run it with sudo.

Example:
  sudo qhost stack deploy shop`,

	"stack cancel": `cancel ends the run of a stack that waits for its turn or works, and the later steps of an update.

- It returns at once; the run ends with the reason 'cancelled', see 'stack runs' and 'stack log <run>'.
- A run still in line, or checking the data directories or pulling the images, ends failed and the stack is unchanged.
- A run that got to stopping the stack or further is rolled back as after a failure, with its data restored where it has a backup.
- No version is locked, but the commit counts as failed: start it again with 'stack deploy'.
- A rollback in progress and work that is no run, such as a backup, cannot be cancelled.
- It asks first (default no); without a terminal it needs --yes, with --agent always. Run it with sudo.

Example:
  sudo qhost stack cancel shop`,

	"stack resume": `resume releases a halted automatic repair of a stack and clears the pause a failed rollback left on it.

- It starts nothing and leaves the stack as it is; the failed commit stays marked.
- The stack runs again on a new commit or with 'stack deploy'.
- Find out first why the rollback failed with 'stack runs' and 'stack log <run>'.
- Run it with sudo.

Example:
  sudo qhost stack resume shop`,

	"stack runs": `runs lists the recorded runs of all stacks, or of one stack, newest first.

- Each run shows trigger, result, duration, the Git tag it set on its commit and the image digest of each service after the run.
- The runs are those of one deploy service; without a stack, all stacks of that service.
- It runs without sudo for an administrator in the group qhost.

Example:
  qhost stack runs shop`,

	"stack log": `log prints the log of the run with the given id, as listed by 'stack runs'.

- On a host with several deploy services it asks all of them and takes the one that knows the run; --engine chooses when several know it.
- It runs without sudo for an administrator in the group qhost.

Example:
  qhost stack log <run>`,

	"stack pause": `pause keeps the maintenance window from starting any run of a stack.

- Manual runs ('stack deploy', 'stack update') and the deployment of new commits are not affected.
- It is kept in the state of the service, survives a restart and is shown by 'qhost status'.
- It is not the pause that 'stack resume' clears after a failed rollback. Repeating it changes nothing.
- Run it with sudo.

Example:
  sudo qhost stack pause shop`,

	"stack unpause": `unpause lifts what 'stack pause' set, so the maintenance window may run the stack again.

- It is kept in the state of the service, survives a restart and is shown by 'qhost status'.
- It is not the pause that 'stack resume' clears after a failed rollback. Repeating it changes nothing.
- Run it with sudo.

Example:
  sudo qhost stack unpause shop`,

	"stack pin": `pin holds the image versions of a stack: the maintenance window never changes them.

- 'stack update' refuses the stack until it is unpinned. New commits of the stacks repository are still deployed.
- It is kept in the state of the service, survives a restart and is shown by 'qhost status'. Repeating it changes nothing.
- It is not the pause that 'stack resume' clears.
- Run it with sudo.

Example:
  sudo qhost stack pin shop`,

	"stack unpin": `unpin lifts what 'stack pin' set, so the maintenance window and 'stack update' may change the image versions of the stack again.

- It is kept in the state of the service, survives a restart and is shown by 'qhost status'. Repeating it changes nothing.
- It is not the pause that 'stack resume' clears.
- Run it with sudo.

Example:
  sudo qhost stack unpin shop`,
}
