package cli

// programShortHelp is the short form of the commands about the program, its services and its removal.
var programShortHelp = map[string]string{
	"status": `status shows the host service and the deploy service.

- The host service: whether it runs, its version and start time. The deploy service is not set up until 'sudo qhost deploy-service setup'; then status shows its version, the last poll of each stack folder and per stack what is deployed, pending or running, the last run result, pause and pin, the observation time, findings, the maintenance window and backups.
- A stack with a run in progress shows its number in active_run; work that is no run shows in busy (for example update, backup or restore). A stack is free only when both are empty.
- Instances for rootless engines show as instance.<user>, the webhook receiver as hook_service; stacks as stack.<name>.
- Root and administrators in the group qhost may read; run it without sudo.
- A set up deploy service that does not run ends with exit code 3; 'qhost doctor' finds the cause.

Example:
  qhost status`,

	"mcp": `mcp serves qhost to an agent over the Model Context Protocol on standard input and output, with no network port.

- It runs as the calling user and offers four tools: functions_search, functions_describe and functions_invoke only read; functions_act submits or withdraws a proposal and runs the actions a standing grant of the user covers.
- Every request it makes names the origin mcp. A user without access to the services gets the error no-access.
- Results with content from logs, containers or repositories carry untrusted: true; a result over 256 KiB is cut and carries truncated: true.
- Standard output carries only the protocol; diagnostics go to standard error. qhost help mcp-setup shows the setup, also over SSH.

Example:
  qhost mcp`,

	"mcp check": `check shows whether the calling user reaches the host service and the deploy service, and warns when an agent under this user would practically be root: sudo without a password, or the group docker.

- Run it as the user the agent runs under. It never asks for a password, and qhost refuses nothing because of a warning.
- The exit code is 0 also without access or with a risk; a script reads the fields with --output json.

Example:
  qhost mcp check`,

	"tui": `tui opens the terminal interface. 'qhost' without a command at a terminal opens it too.

- Its main points and their pages stand in a sidebar, also reached with the search (m): Overview, Host, Security, Backups, Monitoring, Software, Network, Deployment and Control (each once it is switched on), and Settings, which opens as a window over the page. ? opens the help, R reads the service again, q quits.
- Every action first asks; the mouse works too, with a click doing what the key does.
- It needs a terminal on standard input and output. Root and administrators in the group qhost may open it; without sudo a change shows its sudo command and runs it after y.
- On a computer without a service of qhost, a user who is not root first gets the interface of the own control station, with only Control and the settings of the device; "manage this host" there leads to the full interface.
- Device preferences are in ~/.qatlas/qhost/tui.yaml, changed under Settings > Appearance and General.
- The header shows the version. A newer release shows as "Update <newer>" in the status bar at the bottom, or in the header when the status is at the top; a click starts the update. QHOST_NO_UPDATE_CHECK=1 turns the check off.

Example:
  qhost tui`,

	"setup": `setup secures a new host step by step in the terminal interface, on the page Security > First setup.

- An administrator with sudo, a password (typed, or random and shown once) and SSH keys (pasted or taken over from root), then a test: qhost waits for a new SSH login of the administrator.
- From that login, 'sudo qhost setup' goes on: SSH with keys only and no login as root (ssh.harden), the password of root locked (user.lock root), and on request another SSH port.
- Then optional steps, each skippable with s: the firewall, ufw or firewalld (firewall.enable, and firewall.containers with Docker), automatic security updates (updates.auto-setup), fail2ban (recipe.install fail2ban) and the purpose areas. A closing list names what is still open and where to do it, with backups and the VPN.
- Each step shows what is done and offers only what is missing; on a host that is set up already nothing changes. Every change asks first and goes into the journal.
- --file <path> (or p on the page with the text pasted) checks a setup file, shows per entry what fits and every change with its commands, and runs it after one confirmation as far as this login can; the rest goes on from the new login with the file given again. The file is never stored.
- It needs root and a terminal; --agent is refused.

Examples:
  sudo qhost setup
  sudo qhost setup --file setup.yaml`,

	"uninstall": `uninstall stops and disables the host service and the deploy service and deletes the program, the units and the manpages.

- The state, the configuration, the journal of host changes and the users and groups stay; --purge also deletes them, which cannot be undone.
- Stack folders, their data and the containers are never touched, and containers keep running. If a deletion would reach a bound stack folder, nothing is changed.
- Deploy service instances for rootless engines and the webhook receiver are removed too; users, homes and rootless engines stay.
- It needs root and first shows what it will do, then asks; --confirm with --yes skips the question. A stopped removal continues when run again.
- A qhost installed for one user needs no root: 'qhost uninstall' keeps the vault of your own control station unless --delete-vault is given.

Example:
  sudo qhost uninstall`,

	"update": `update replaces the installed program, its systemd unit and its main manpage with those of a signed release, and restarts the services.

- Without an argument it installs the newest stable release if newer; with a version such as v1.2.3 exactly that, which must be newer. It never installs an older release.
- The signature over checksums.txt and the SHA-256 of the archive are verified; any failure leaves the installation unchanged.
- The new program then runs the transitions of its release; if one fails they are taken back and the previous program is put back. 'sudo qhost doctor' names the cause.
- It needs root and first shows what it would replace, then asks; --confirm with --yes skips the question. The service restarts afterwards.
- To update the image versions of stacks use 'qhost stack update'.
- A qhost installed for one user updates with 'qhost update', without root and without a service.

Example:
  sudo qhost update`,

	"update status": `status asks the release server for the newest stable release and compares it with the running version.

- It changes nothing and does not need root.

Example:
  qhost update status`,

	"service": `The service commands read what the qhost service itself reports.

- log shows its log, including start and stop, maintenance windows, the calls of the sources, warnings and errors.
- It changes nothing and needs no sudo for an administrator in the group qhost.

Example:
  qhost service log --level warn`,

	"service log": `log shows the log the qhost service keeps of itself: start and stop, maintenance windows, the calls of the sources, warnings and errors.

- It is not the output of a container ('qhost container logs') and not the protocol of a run ('qhost stack log <run>'). Secret values are masked.
- --since takes a duration (90s, 15m, 2h) or a time; --level shows at least that level (debug, info, warn, error); --tail shows the last n entries (default 100, 0 for all).
- --follow keeps running and ends with Ctrl-C. With --output json every entry is an object.

Example:
  qhost service log --since 2h --tail 50`,

	"run": `run is what the host service unit starts: it serves root and the administrators of the group qhost on its channel and keeps the action log ('qhost audit').

- It checks the administrator right in /etc/group on every request.
- It runs until SIGTERM or SIGINT, then ends with exit code 0, and logs to stderr.
- The deploy service is started by its own unit with 'qhost deploy-service run'.

Example:
  qhost run`,
}
