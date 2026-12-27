package cli

// stackRunShortHelp is the short form of the commands under 'stack' that update, return, start or stop stacks.
var stackRunShortHelp = map[string]string{
	"stack": `The stack commands act on the stacks of the bound stacks repository through the running service.

- Run 'qhost stack <command> --help' for one command.

Example:
  qhost stack list`,

	"stack list": `list reads the working copy of the bound stacks repository and lists each stack with its image version variables, their current values, its update mode, ceiling and trigger.

- A stack with a promote source shows it and the versions it runs. A stack that cannot be read shows its problem and does not hide the others.
- The column findings counts the errors and warnings of 'qhost stack check'.
- Run it after 'qhost repo set'; it reads the working copy as it is and does not fetch. It needs no sudo for an administrator in the group qhost.
- On a host with several deploy services it asks all of them; each entry shows its engine.

Example:
  qhost stack list`,

	"stack update": `update moves the image version variables of each named stack to the version its settings allow, asking the registries now.

- --version names the version instead, also above the ceiling, for exactly one stack; --var names the variable it raises if the stack has several.
- Each step pulls the new version first, stops the stack, backs up its data if it has backup rules, commits the version to .env, pushes it, starts and checks the stack. A failing step is rolled back; one that ends not-ready is not.
- A version whose update failed is locked for its variable until a higher one appears; --version with exactly that version tries it again.
- A stack that has no settings, was never deployed, has local changes, is paused or runs is refused: with one stack the call fails, with several it shows refused and the others still run. Exit code 1: not updated, 4: not-ready.
- Run it with sudo; one stack without --version also runs without sudo when a grant for update.run covers it.

Example:
  sudo qhost stack update shop`,

	"stack updates": `updates lists, per stack and image version variable, the current version, the version the settings allow (available), next (the first step on the way there, when it differs) and major_available, which is never taken automatically.

- Without --refresh it shows the last check with its time; --refresh asks the registries now. Both run without sudo; without root a stack is asked at most every 5 minutes and the stored result shows cached, and a grant for update.check lifts the wait for a named stack.
- --changelog shows the release notes instead.
- --suggest <stack> shows the tag filter derived from the running version, the tags that pass it and the changelog repository; --var and --filter narrow it. Nothing is stored and it needs no sudo.
- origin is environment for a variable that gives a service an image to start itself, as in RUNNER_IMAGE=${RUNNER_IMAGE:-name:1.2.3} under environment:, and empty for the image of a service. qhost pulls that image before the restart and does not compare fingerprints.
- Statuses: current, update, not-comparable, error. Without update.tags only complete MAJOR.MINOR.PATCH tags are candidates.

Example:
  qhost stack updates --refresh`,

	"stack promote": `promote sets every image version variable of <target> whose image <source> also runs to the version the source runs.

- The versions come from the commit the source deployed last. The run is an update of the target with the same steps and rollback on failure; 'qhost stack rollback' goes back afterwards.
- With one argument the source is the update.promote_source setting of the target. A lower version is refused, the same version succeeds with nothing to do.
- The source is refused when its last run did not succeed or it is not healthy.
- Without --confirm it shows the versions and changes nothing. --confirm is bound to the source commit shown; --source-commit runs exactly that one. Exit code 1: not succeeded, 4: not-ready.
- Needs sudo. See 'qhost help promote'.

Example:
  sudo qhost stack promote staging shop --confirm`,

	"stack rollback": `rollback sets the image version variables that the update run <run> changed back to the values they had before it.

- Run ids come from 'qhost stack runs <stack>'. The run must be an update step that succeeded or ended not-ready.
- --restore-data or --keep-data is required: restore puts back the backup the update made and loses everything written since; keep leaves the data, which an older version may not understand. See 'qhost help backups'.
- It is a secured run of its own, rolled back like any run when it fails. After a success the stack is pinned until 'qhost stack unpin'.
- It asks first (default no); without a terminal it needs --yes, with --agent always. Exit code 1: failed, 4: not-ready. Run it with sudo.

Example:
  sudo qhost stack rollback shop <run> --keep-data`,

	"stack start": `start starts the containers of the stack, clears the stopped mark and runs the stack's check.

- Missing containers are created from the last rollout. A stack that was never deployed, or changed since and missing containers or a network, fails: deploy it with 'qhost stack deploy'.
- Existing containers are created anew only when a network of the stopped stack is gone, after a question of its own that --recreate answers, not --yes. Volumes and data stay.
- It is refused while a run is active. It asks first (default no); without a terminal it needs --yes, with --agent always. Run it with sudo.
- See 'qhost help containers' and 'qhost help grants'.

Example:
  sudo qhost stack start shop`,

	"stack stop": `stop stops the containers of the stack without removing them and sets the stopped mark.

- New commits, the maintenance window and updates leave the stack stopped, and 'qhost status' and 'qhost stack list' show it. Only 'qhost stack start' clears the mark.
- A stop or removal outside qhost counts as wanted too, see 'qhost help containers'.
- It is refused while a run is active. It asks first (default no); without a terminal it needs --yes, with --agent always. Run it with sudo.
- During the observation after an update it turns off the monitoring and with it the automatic return.

Example:
  sudo qhost stack stop shop`,

	"stack restart": `restart restarts the containers of the stack and runs the stack's check.

- A stack that is stopped, through qhost or as a whole outside it, is refused: use start.
- It is refused while a run is active. It asks first (default no); without a terminal it needs --yes, with --agent always.
- Run it with sudo, or without when a grant for stack.restart covers the stack. During the observation after an update it interrupts a data migration that still runs.

Example:
  sudo qhost stack restart shop`,

	"stack datadir": `datadir creates the data directories that the finding 'data-dir-missing' of the stack lists, below the stack folder, then starts a run like 'qhost stack deploy'.

- Without a finding it changes nothing. --owner UID:GID defaults to the one the finding proposes; --mode defaults to 0750.
- Existing directories are never changed, nothing outside the stack folder is touched, and a symlink on the way refuses the command.
- It prints what it would create and asks first (default no); without a terminal it needs --yes, with --agent always. Needs sudo.
- See 'qhost help data-directories'.

Example:
  sudo qhost stack datadir shop --owner 1000:1000`,

	"stack remove": `remove deletes a stack for good: containers, volumes, the folder with its data, backups, routes, webhooks and grants. This cannot be undone.

- The runs, the Git history and the states on backup targets stay.
- It shows the plan first. --plan shows only that, without sudo for an administrator in the group qhost.
- At a terminal you type the name of the stack; without one --confirm-stack repeats it. --yes is not enough.
- A port stays open in the firewall unless you confirm it, or name it with --close-port.
- If it stops half way it names what is not done; the same command goes on.
- Only stacks of the system engine. Needs sudo. See 'qhost help stack-removal'.

Example:
  sudo qhost stack remove shop`,

	"stack size": `size shows the last measurement of one stack or, without an argument, of every stack.

- It shows the size of data/, each named volume and image, the last backup, the expected next backup, the free space where backups are kept and the time measured; 'at least' marks a part measured only partly.
- A line warns when the free space is below the expected backup; nothing is blocked.
- --measure measures now, which can take a while, and needs the stack. The service also measures at the first deploy, before a backup and every six hours.
- It needs no sudo for an administrator in the group qhost. See 'qhost help backups'.

Example:
  qhost stack size shop --measure`,

	"stack move-check": `move-check shows what moving a stack to another host would take along, what blocks it and what it warns of.

- The first lines say whether the stack can be exported and whether it can be imported into a source that exists.
- Blocks stop the move: a stack that is the whole folder of its source (only for 'stack import --into'; it can still be imported as a source of its own), a stack of a recipe, changes not committed, a run going on, a bind mount or volume with its data outside the stack folder (system paths such as the Docker socket, network drives such as nfs and cifs included) and files the compose files need outside it (env_file, secrets, build context).
- What could hide a block but could not be checked (a path with an unset variable, files named by include or extends, a compose file that cannot be read) is listed under 'not checked' and makes the answer 'not clear yet'.
- Warnings name what stays behind: an absolute path to a folder inside the stack, external networks and volumes, volumes without a name, the way a database is dumped, the webhook, grants, promote_source of other stacks and registry logins (only the registry is named).
- It also lists the routes, the published ports with the reason of the firewall and the images with their architecture. What could not be read is named under 'not checked' and is unknown, not empty.
- It only reads and shows no value of .env, secrets.env or a command. It needs no sudo for an administrator in the group qhost.

Example:
  qhost stack move-check shop`,

	"stack export": `export writes a stack into one encrypted file, to move it to another host.

- The file holds the stack folder with secrets.env and the data folders, the settings, the named volumes, a fresh dump of each database and a list of the images, routes and ports. Name a new file ending in .tar.age outside every source; it is yours (0600) and never replaces another.
- qhost makes a passphrase and shows it once. Save it before you confirm: the file cannot be opened without it, and qhost cannot show it again.
- The stack stops for the export and stays stopped; 'sudo qhost stack start' starts it again. If the export fails, the stack starts again when it ran before. --keep-running leaves it running, but then the files in the archive need not fit together.
- What 'qhost stack move-check' lists as a block refuses the export before anything stops.
- A stack of a rootless engine goes only into a rootless engine of the other host. --engine names the engine when several have a stack of that name.
- Without --confirm it only shows what it would do (exit code 2). An agent cannot run it.

Example:
  sudo qhost stack export shop /root/shop.tar.age --confirm`,

	"stack import": `import sets up the stack of an archive that 'qhost stack export' wrote on another host.

- It asks for the passphrase and shows a preview first. Read it: anyone can make an archive, and the stack gets the rights its files ask for on this host. --plan shows only the preview.
- The import makes the folder /srv/<stack> (or --folder) as a source of its own, copies the data, fills the volumes, loads the dumps, starts the stack and waits for its first run.
- --into <id|folder> puts the stack into a source that exists instead: one commit with its folder and settings, pushed when the source has a remote. If the import fails, another commit reverts it.
- A stack of a rootless engine goes only into a rootless engine; --engine rootless:<user> chooses one of several.
- If a step fails or you press Ctrl-C, everything it made is taken back; the archive never changes.
- Once the stack runs, the import adds its routes and opens its ports as the preview lists them; what is a conflict or fails is named with the command and does not take the import back.
- Webhooks, grants and registry logins are not set up. ACLs move only between rootless engines.
- --enable-deploy sets up a missing deploy service of the system engine first. Without --confirm nothing is imported (exit code 2). An agent cannot run it.

Example:
  sudo qhost stack import /root/shop.tar.age --confirm

See 'qhost help stack-move'.`,
}

// stackConfigShortHelp is the short form of the commands under 'stack handover', 'stack secret' and 'stack settings'.
var stackConfigShortHelp = map[string]string{
	"stack handover": `A control station of the role propose can lead the handover of a stack from one host to another. Each step on a host is a proposal that a person approves there.

- The archive goes through the control station encrypted for a key of the target, so the station cannot read it.
- See 'qhost help stack-move'.

Example:
  qhost stack handover list`,

	"stack handover list": `list shows the handovers of stacks to (side source) or from (side target) this host, newest first.

- The fingerprint of the key and the checksum of the archive must be the same on both hosts: compare them before you approve a proposal.
- needs-admin waits for a person. On the source, start the stack with 'sudo qhost stack start' only when it does not run on the target; on the target see 'stack handover resolve'.
- It shows no key or receipt. It needs no sudo for an administrator in the group qhost.

Example:
  qhost stack handover list`,

	"stack handover resolve": `resolve says on the target how an import ended that nobody reported, for a handover in the state needs-admin.

- --outcome imported: the stack runs rightly on this host. It is refused when the stack is not set up here or is stopped.
- --outcome failed: nothing of the stack is left here, so the old host starts it again. It is refused as long as the stack is set up here.
- Without --confirm it changes nothing (exit code 2). Run it with sudo. An agent cannot run it.

Example:
  sudo qhost stack handover resolve <id> --outcome imported --confirm`,

	"stack secret": `The secrets of a stack live in its secrets.env, which exists on this host only and is never versioned.

- A key should stand in secrets.env or in .env, not in both: secrets.env wins at deploy. Values are never shown or logged.
- A change does not redeploy the stack: it applies at the next deployment, so run 'qhost stack deploy <stack>' afterwards.
- list needs no sudo for an administrator in the group qhost; set and delete need sudo.

Example:
  qhost stack secret list shop`,

	"stack secret set": `set stores the value of a secret key in the secrets.env of the stack and replaces an existing key.

- The value is read without echo at a terminal, otherwise from standard input; it is never an argument.
- A key has 1 to 128 characters (letters, digits, '_', '.', '-'), starting with a letter or '_'. A value has 4 to 8192 bytes of text without control characters.
- A key that also stands in .env is set with a warning, as secrets.env wins at deploy and .env stays in Git. The version variable of an image is refused, as updates write .env. The file is created with mode 0600. The command waits for a run of the stack to end.

Example:
  sudo qhost stack secret set shop DB_PASSWORD`,

	"stack secret list": `list shows the keys in the secrets.env of the stack, never their values.

Example:
  qhost stack secret list shop`,

	"stack secret delete": `delete removes the key from the secrets.env of the stack and keeps the rest of the file.

- The stack is not redeployed; a deployment without a key the Compose files need fails.
- The value is lost: at a terminal it asks first (default no); without a terminal it needs --yes, with --agent always.

Example:
  sudo qhost stack secret delete shop DB_PASSWORD --yes`,

	"stack settings": `settings shows the settings of the stack with every default written out. The service keeps them in the stacks repository and changes them only on request.

- --output json gives the object 'stack settings set' takes as its settings member. Human formats also show backup_source and backup_saves.
- The object has the members version, compose, update, backup, check and promote, each optional except version; 'qhost help stack-settings' describes them.
- A stack without settings is deployed but never updated.
- set replaces the settings, remove deletes them; both commit and push to the stacks repository.

Example:
  qhost stack settings shop --output json`,

	"stack settings set": `set replaces all settings of the stack with the object read from --file, as YAML or JSON; '-' reads standard input.

- A member left out takes its default, so give the whole object, for example the settings member of 'qhost stack settings <stack> --output json' with the changes made.
- The service checks the settings, commits them, pushes the commit and moves the working copy to it; the deploy key needs write access to the branch. It waits until no run is active.
- Settings that do not fit change nothing; equal settings commit nothing (changed false).

Example:
  sudo qhost stack settings set shop --file settings.yaml`,

	"stack settings remove": `remove deletes the settings of the stack: the service commits the removal of its settings file and pushes the commit.

- The deploy key needs write access to the branch. It waits until no run is active.
- Afterwards the stack is deployed but never updated, and its backup, check and compose settings are gone.
- A stack without settings is reported and nothing is committed.

Example:
  sudo qhost stack settings remove shop`,
}
