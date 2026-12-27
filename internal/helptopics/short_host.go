package helptopics

// The short forms of the topics on the host, access, proposals and setup. The complete text of each is the
// topic's own constant, shown in the manpage and with --agent.

const proposalsShort = `A proposal asks for a change of the setup or of the host without sudo. An administrator in the group qhost submits it; only a person with root decides.

- Kinds: source-add, source-move, stack-settings, window, notify-channel, host-notify-channel, grant, stack-hold, stack-action, stack-promote, stack-datadir, update-version, rollback, source-changes, stack-backup, notify-test, host-notify-test, window-reset, storage-clean, host-storage-clean, hook-service-refresh, notify-remove, host-notify-remove, grant-remove, credential-delete, hook-remove, host-change and command. Content is a JSON object with only the fields the kind names; secrets are never part of it.
- submit, list, show and withdraw run without sudo; sudo qhost proposal approve and reject need a person at a terminal and refuse --agent.
- The fingerprint identifies exactly the content; approval is accepted only for the content you saw.
- The kind source-changes names a stack folder, commit or discard, and its files as paths; the service binds it to the head and a hash of each file, and an approval after a change is refused with proposal-changed. Only root sees the diff.
- The kind command (shell commands) is off until root turns it on with sudo qhost proposal commands enable, and nothing checks or undoes it.
- A control station of the role propose may submit the kind host-change; its proposals name it as the submitter. It alone may submit station-device, which gives another device access: compare the key fingerprint before you apply it, and station-profile, which assigns a profile and matches the host: sudo qhost host apply --proposal <id> shows every change first.
- Qatlas Host itself proposes countermeasures for a suspicion of a break-in; their submitter is "qhost itself", which nobody else can set. See qhost host security show.
- At most 20 open proposals per submitter, 64 KiB each; an open proposal expires after 14 days.

Examples:
- qhost proposal submit --kind window --file window.json
- qhost proposal submit --kind source-changes --reason "new image tag" --file changes.json
- sudo qhost proposal approve <id>

The complete text is in the manual: man qhost.`

const grantsShort = `A standing grant lets a person with root allow a user one action for one stack, which the user can then take without sudo. The service must run.

- sudo qhost grant add <user> <action> <stack> [--expires YYYY-MM-DD] allows it, qhost grant list shows the grants with their state, sudo qhost grant remove <id> withdraws one.
- The actions are stack.restart, container.restart, update.check and update.run, and no others.
- The user must be an administrator in the group qhost; the grant covers exactly the matching command of that one stack.
- A grant is valid, or listed as expired, stack-missing or user-changed until removed.
- A user can ask for a grant with qhost proposal submit --kind grant.

Examples:
- sudo qhost grant add alice stack.restart shop --expires 2030-01-31
- qhost grant list --user alice

The complete text is in the manual: man qhost.`

const hostAdminShort = `The host commands read the local users, groups and folder permissions and change them through registered actions. Reading changes nothing; changing needs root.

- Reading: qhost host users|user|groups|group|folder, and sudo qhost host file <path>; they run without sudo for root and the administrators of the group qhost.
- Changing: sudo qhost host apply <action> [args...]. It shows the sentence and the exact commands, then asks; --confirm skips the question, for scripts and agents. Without it nothing changes where nobody can answer (exit code 2).
- Every change is a journal entry with its undo: sudo qhost host journal lists them, sudo qhost host undo <journal-id> takes one back.
- Secrets, passwords and key texts are read from standard input only.
- Nobody takes administrator rights from themselves or deletes the last administrator; the admin group (sudo, on RHEL wheel) and qhost are neither renamed nor deleted.

Examples:
- sudo qhost host apply user.lock anna
- sudo qhost host apply user.lock anna

The complete text is in the manual: man qhost.`

const hostTUIShort = `Host in the terminal interface shows the users and groups of this host, its files and folder permissions, the proposals of administrators, the latest changes with undo and the action log.

- It reads the account files and the file system directly, so it works without the deploy service and without sudo; what only root can read shows as unknown.
- Every change shows a sentence, the exact commands and y or n; y hands the terminal to sudo qhost host apply, which asks for the password itself.
- Passwords and SSH keys are typed into a hidden field and reach the command on standard input only.
- Changes shows the latest 50 changes and undoes one; Log shows the latest 200 entries of the action log with the result of qhost audit verify.
- Proposals lists proposals of administrators; y approves and x rejects after a question.

Example:
- sudo qhost tui

The complete text is in the manual: man qhost.`

const credentialsShort = `The service keeps its own secrets in a private store that only the service user can read. Listing runs without sudo for an administrator in the group qhost; setting and deleting need sudo.

- Every remote stack folder has its own deploy key: qhost key generate [--dir <path>], key set, key show; the private key never leaves the service.
- qhost credential set|list|delete manages registry and notification credentials; the value is read without echo and never from an argument, and list never shows values.
- A registry credential is named registry.<host> with the value <user>:<token>; a GitHub token for changelogs is named github.com.
- Each deploy service, system or rootless, keeps its own keys and credentials; --engine names one.

Example:
- sudo qhost credential set registry.docker.io

The complete text is in the manual: man qhost.`

const deploySetupShort = `qhost runs as two services: the host service as the system user qhost without access to the container engine, and the deploy service, which rolls out the stacks as root confined by a systemd sandbox.

- The installer sets up the host service with its root helper, not the deploy service; sudo qhost deploy-service setup [--confirm] [--yes] sets up the deploy service and shows what it does first. The terminal interface offers it with O.
- Until then, commands that need the deploy service end with exit code 3 and qhost status shows it as not set up.
- Each rootless Docker engine gets its own instance: qhost deploy-service setup --rootless <user>.
- sudo qhost uninstall [--purge] removes both services after showing what it does.

Examples:
- sudo qhost deploy-service setup
- sudo qhost deploy-service setup --rootless alice

The complete text is in the manual: man qhost.`

const hookSetupShort = `The webhook receiver is a third service, qhost-hook. It accepts only calls to the secret address of a stack and drops an empty marker file that the deploy service of the stack reads. A person sets it up; the installer does not.

- sudo qhost hook-service setup [--listen <host:port>] shows what it does and asks first; the default address is 127.0.0.1:8480.
- sudo qhost hook add <stack> creates the secret and prints the path /hook/<secret>; only its SHA-256 is stored.
- A caller sends an empty POST to that path; any other method, path or secret gets 404.
- The receiver speaks plain HTTP: publish it through a reverse proxy that terminates HTTPS and forwards only /hook/.
- It never reaches the container engine, runs no command and starts no deploy itself.

Example:
- curl -X POST https://hooks.example.test/hook/<secret>

The complete text is in the manual: man qhost.`
