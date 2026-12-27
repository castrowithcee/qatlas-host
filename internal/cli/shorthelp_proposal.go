package cli

// proposalShortHelp is the short form of the commands under 'proposal'.
var proposalShortHelp = map[string]string{
	"proposal": `A proposal asks for a change of the setup, for example a stack folder, or of the host, for example a user. The service that owns its kind checks and stores it and changes nothing.

- The host service keeps the kinds host-change, station-device and station-profile (from control stations only), command, host-notify-channel, host-notify-test, host-notify-remove, host-storage-clean, hook-service-refresh and hook-remove, a deploy service every other kind; list shows the proposals of all services with their engine.
- Every command runs without sudo for an administrator in the group qhost. The submitter or root may withdraw a proposal.
- approve and reject are for root at a terminal; a proposal of the host is approved with 'sudo qhost host apply --proposal <id>'.
- See 'qhost help proposals'.

Example:
  qhost proposal list`,

	"proposal submit": `submit sends the content of a proposal to the service of its kind, which checks and stores it, and prints its id. Nothing on the host changes.

- The content is a JSON object in the schema of the kind, read from --file or, without it or with '-', from standard input, at most a little over 64 KiB.
- Kinds: source-add, source-move, stack-settings, window, notify-channel, grant (for yourself only), source-changes (commit or discard named files of a stack folder; paths only), stack-hold (pause, unpause, pin, unpin or resume of a stack), stack-action (start, stop, restart, deploy or cancel of a stack; cancel can roll a run back), stack-promote (a stack takes the versions another stack runs), stack-datadir (missing data directories with owner and mode), update-version (a version the stored update check offers, also above the ceiling), rollback (a stack and an update run; never a data choice), stack-backup (a stack), notify-test and host-notify-test (a channel that exists), window-reset (the own window of a deploy service), storage-clean and host-storage-clean (data past the retention of one service), hook-service-refresh (restart the webhook receiver), notify-remove, host-notify-remove, grant-remove, credential-delete and hook-remove (an object that exists; the approval warns what is gone afterwards), host-change (one action of 'qhost help host-admin'; never a password) and command (one to 10 commands and a reason, accepted only while an administrator has turned it on).
- --reason says in one to three sentences, at most 500 characters, why the change is proposed; the person who decides reads it first, and the approval covers it.
- See 'qhost help proposals' for the schema of each kind.

Example:
  echo '{"path": "/srv/shop"}' | qhost proposal submit --kind source-add`,

	"proposal list": `list shows every proposal of the host service and of every deploy service with its id, kind, service, engine, state, submitter and times.

- A proposal of a control station names it as the submitter, such as 'control station office'.
- A proposal of the host has no engine. An open proposal past its time shows as expired.
- A service that is not running or not set up is named on standard error and the others are listed; it fails only when none answers.

Example:
  qhost proposal list`,

	"proposal show": `show prints a proposal with its fingerprint, the submitter, the reason as text of the submitter and the content as it was submitted.

- For a proposal of the host it also prints the sentence and the commands of the change, and the type, fingerprint and comment of each proposed SSH key.
- For the kind station-profile it prints the profile line by line; 'sudo qhost host apply --proposal <id>' shows what it changes.
- For the kind command it prints commands and reason word for word, control characters replaced, with the notice: unchecked, no computed effect, no undo.
- For the kind grant it prints user, action, stack, expiry, whether the stack has a backup and a check, and the reason in quotes.

Example:
  qhost proposal show <id>`,

	"proposal withdraw": `withdraw closes an open proposal of your own as withdrawn; root may withdraw any.

- It changes nothing else.

Example:
  qhost proposal withdraw <id>`,

	"proposal approve": `approve shows the proposal and, below it, what applying it would change, then applies it the way the matching command does ('source add', 'stack settings set', 'window set', 'notify add', 'grant add', 'stack update --version', 'stack rollback').

- Right before anything is changed the proposal and its effect are worked out again; if either differs from what you saw, nothing is applied and the new effect is shown.
- Only a person at a terminal may approve: there is no --yes, and --agent and input that is no terminal are refused. Run it with sudo. A proposal of the host is applied with 'sudo qhost host apply --proposal <id>' instead.
- --fingerprint approves without a question, bound to the proposal as you reviewed it with 'proposal show'. Without --confirm it shows the effect and asks once; where nobody can answer it stops with exit code 2, taking no approval.
- --url replaces the proposed address, --expires sets the last day of a grant, --keep-data or --restore-data is the data choice a rollback needs, --engine picks the window of an engine.
- The handover of a stack to another host: the export stops the stack and encrypts it for the key shown; the import shows the preview of 'stack import' and takes --folder or --into; the removal asks for the name of the stack like 'stack remove' and takes --close-port. Compare the fingerprint and the checksum with 'qhost stack handover list' on the other host.

Example:
  sudo qhost proposal approve <id>`,

	"proposal reject": `reject closes an open proposal as rejected, at the host service for a proposal of the host and at the deploy service that stores it otherwise.

- The reason is kept at most 300 characters long and shows in 'qhost proposal show' for the submitter. Nothing on the host changes.
- Only a person at a terminal may reject: --agent and a process without a terminal are refused. Run it with sudo.

Example:
  sudo qhost proposal reject <id> --reason "not needed"`,

	"proposal commands": `A proposal of the kind command carries shell commands and a reason for a change that no registered action covers.

- It is accepted only while the switch is on; it is off until root turns it on. Turning it off keeps the open proposals of this kind.
- qhost never runs the commands by itself, and nothing checks them.
- enable and disable need sudo; status needs no sudo for an administrator in the group qhost.

Example:
  qhost proposal commands status`,

	"proposal run": `run is the only way the commands of a proposal of the kind command run, and only while the switch of 'qhost proposal commands' is on.

- It shows the commands and the reason as text of the submitter. It then asks; where nobody can answer it runs nothing.
- With --confirm and the fingerprint as you reviewed it (or an answer at the terminal) it runs the commands one after the other with /bin/sh -c as root, each with a time limit (--timeout, 5 minutes by default, at most 1 hour). The first one that does not exit with 0 ends the run.
- Output is cut at 64 KiB. The commands, exit codes and the human behind sudo go to the journal, not to be undone.
- Needs sudo and a person at a terminal: --agent is refused.

Example:
  sudo qhost proposal run <id> --fingerprint <fingerprint>`,
}

// repoShortHelp is the short form of the commands under 'repo'.
var repoShortHelp = map[string]string{
	"repo": `The service clones each stacks repository over SSH into its own stack folder, with a deploy key per folder, and keeps the servers' host keys in its own known_hosts file.

- set, fetch and rekey change the host and probe asks a git server for its host key: run all four with sudo.

Example:
  sudo qhost repo probe <ssh-url>`,

	"repo set": `set shows the SSH host key of the server with its SHA256 fingerprint the first time, stores it only after you confirm it, and then clones the repository into the stack folder --dir.

- Confirm at a terminal by answering, without a terminal with --fingerprint. A host pinned with another key is refused; only 'repo rekey' replaces it.
- --dir is required and can be any absolute path. It must be empty or already a clone of this URL; a folder that does not exist is created after you confirm its path, or with --create.
- --engine is system (default) or rootless:<user> with a deploy service instance set up. The engine of a folder never changes silently.
- The folder is added to the systemd drop-in of the service, which restarts once. A folder bound earlier is never rebound to another URL.

Example:
  sudo qhost repo set <ssh-url> --dir /srv/stacks`,

	"repo fetch": `fetch updates the remote-tracking branch of every bound repository and reports per stack folder whether it differs from the working copy.

- The working copies themselves are not changed.
- A host key that differs from the pinned one aborts the fetch of that folder; it fails only when no folder could be fetched.
- --dir fetches only that bound stack folder.

Example:
  sudo qhost repo fetch`,

	"repo probe": `probe connects to the server of the SSH address, which leaves the host, and prints host, port, key_type, public_key, the SHA256 fingerprint and whether that key is pinned.

- Compare the fingerprint with the git platform before you pass it to --fingerprint of 'repo set', 'source add', 'source remote' or 'source compare'.
- Nothing is stored. Run it with sudo.
- A host pinned with another key is shown with changed and pinned_fingerprint, the old fingerprint.
- See 'qhost help repository'.

Example:
  sudo qhost repo probe <ssh-url>`,

	"repo rekey": `rekey replaces the pinned host key of a git server that changed its key with the one it presents now.

- Verify the new fingerprint with the git platform first, then pass the old one to --from and the new one to --to. Both are required; --yes does not replace them.
- Both are checked again against the known_hosts file of the instance and the server. Every entry of the host is replaced, the old file stays next to it as a backup.
- The address must be the one of a bound repository. Undo it by running rekey again with the fingerprints swapped.
- Run it with sudo. See 'qhost help repository'.

Example:
  sudo qhost repo rekey <ssh-url> --from SHA256:<old> --to SHA256:<new>`,
}
