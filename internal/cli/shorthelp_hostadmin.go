package cli

// hostAdminShortHelp is the short form of the commands under 'host'.
var hostAdminShortHelp = map[string]string{
	"host": `The host commands read the local users, groups and folder permissions, read files as root, change the host through registered actions and read the load of the host.

- users, user, groups, group and folder change nothing; only root and the administrators of the group qhost may use them. Whether an account is locked or expired and its SSH keys are shown only to root.
- file reads a folder or file as root. apply, undo, confirm and journal change the host or read its journal and need root; apply --proposal applies a proposal after a person reviewed it, and confirm keeps a change with a deadline from a new login.
- auth-events and ssh-keys read the SSH login attempts and the fingerprints of the SSH keys through the root helper; they need no sudo.
- firewall shows the firewall and the ports that can be reached from outside; it needs no sudo but reads the rules only as root.
- services lists the services of the host and service shows one with its log; both change nothing.
- usage reads the current load, usage-history its history, usage-history-settings turns the history on or off and sets how long it is kept; resource-alerts shows scarce disk, inodes, memory or load, resource-alert-settings sets the thresholds.
- security lists what the security watch found, newest first, and marks a login origin as known (needs sudo).
- Every change is recorded in the action log ('qhost audit'). See 'qhost help host-admin'.

Example:
  qhost host users`,

	"host apply": `apply runs one registered action as root: it records the previous state in the journal, runs the commands, checks the result and restores the previous state if the change or its check fails.

- It first shows the sentence and the commands on standard error, then asks; --confirm skips the question, for scripts and agents. A protection rule refuses a change before anything runs.
- A change that would lose a change made by hand to a file of a recipe refuses and shows the difference; --replace-changed=<version>:<path> gives up exactly that content.
- A secret input (a password, an SSH key) is read from standard input only, never from an argument; file.write takes its content, up to 1 MiB, the same way.
- With --proposal it applies an open host-change proposal: it checks it again, applies nothing if it differs from what was shown, and keeps the result on the proposal. --fingerprint binds the run to the proposal as you reviewed it.
- A proposal of the kind station-profile assigns a profile and runs the changes that follow. --without <number> leaves a change out; without a terminal to ask at, --expect-effect repeats the effect fingerprint of the preview.
- Only a person at a terminal may apply a proposal; --agent and a process without a terminal are refused.

Example:
  sudo qhost host apply --proposal <id>`,

	"host undo": `undo runs the inverse of a reversible change as root, with the same protection rules, check and restore as 'host apply'.

- It records the undo as a new journal entry and reports it to the action log.
- It first shows the sentence and the commands on standard error, then asks; --confirm skips the question, for scripts and agents.

Example:
  sudo qhost host undo <journal-id>`,

	"host journal": `journal lists the latest changes of the host, newest first, with what an undo of each would do.

- The journal is readable by root only.

Example:
  sudo qhost host journal`,

	"host display-name": `display-name shows, sets or clears the display name of the host: a short text for people, such as Shop production, that notifications show next to the host name of the system.

- The name is empty by default, at most 64 characters, without control characters. The host name of the system is never changed.
- It is the file /etc/qhost-deploy/display-name.json; a change applies without a restart.

Example:
  qhost host display-name show`,

	"host display-name show": `show prints the display name of the host.

- It reads /etc/qhost-deploy/display-name.json; a missing file means no name.
- It changes nothing and needs no sudo.

Example:
  qhost host display-name show`,

	"host display-name set": `set stores the display name of the host.

- It writes /etc/qhost-deploy/display-name.json and needs sudo. The name is at most 64 characters, without control characters.
- A file that cannot be used is never overwritten.

Example:
  sudo qhost host display-name set "Shop production"`,

	"host display-name clear": `clear removes the display name of the host, so messages show the host name alone.

- It writes /etc/qhost-deploy/display-name.json and needs sudo.

Example:
  sudo qhost host display-name clear`,

	"host ssh": `ssh shows the settings with which the SSH server lets people log in and whether they amount to keys only and no login as root.

- It reads them with sshd -T, which needs root, and changes nothing. The action ssh.harden of 'host apply' changes them.
- ports lists the ports SSH listens on, port_changed says that they differ from 22, and suggested_port is a random free port between 10000 and 32767 that is no well-known port, firewall_leads names the firewall qhost leads (ufw or firewalld, empty for none), and login_port is the port this SSH login came in on (0 when unknown). The actions ssh.port and ssh.port-finish move SSH to another port (qhost help host-admin).

Example:
  sudo qhost host ssh`,

	"host firewall": `firewall shows which firewall leads the host and which ports can be reached from outside, and changes nothing.

- The firewall is ufw, firewalld, nftables, iptables, the one of Plesk, or none. It also says whether qhost can lead it (ufw, firewalld) or only assesses it; a firewall that Plesk leads is foreign and is not changed.
- The ports are the ones the host listens on and the ones Docker publishes, each with protocol, address, origin (a service of the host, or a container with its engine) and whether the firewall lets it through: open, blocked, limited, local or unknown.
- The rules of the firewall need root. Without root the command shows what can be seen without them, says so, and reports every port that is not on the host itself as unknown. Docker publishes ports in front of the input rules of the firewall.

Example:
  sudo qhost host firewall`,

	"host confirm": `confirm keeps a change that 'host apply --revert-after' made, so the root helper does not take it back at its deadline.

- It must run in an SSH login that began after the change: a login that was already open, tmux, screen and the console are refused.
- Only a person at a terminal may confirm; --agent and a process without a terminal are refused.

Example:
  sudo qhost host confirm <journal-id>`,

	"host file": `file reads a folder or file as root and changes nothing.

- A folder is listed with name, kind (file, folder, link or other), size, owner, group, permissions and modification time of each entry.
- A file shows the same and its content; a file that is too large or binary shows only that, with an empty content.
- A link is never followed: a link as the path shows only itself and its target.

Example:
  sudo qhost host file /etc/hostname`,

	"host services": `services lists every service of the host and changes nothing.

- Each row has the state (running, stopped or failed) and whether the service starts at boot. Failed services come first, then running, then stopped.
- own marks the services of qhost, which this host page lists but does not control.
- Reading needs no root. Starting, stopping, restarting, enabling and disabling run through 'qhost host apply' (service.start and the others).

Example:
  qhost host services`,

	"host service": `service shows one service by its full unit name, such as nginx.service, and changes nothing.

- It shows the description, the state and since when the service is in it, whether it starts at boot, and the last log lines (--lines, 1 to 200).
- The journal needs root or the group adm or systemd-journal. Without it log_available is false and no lines are shown; run the same command with sudo to read them.

Example:
  sudo qhost host service nginx.service --lines 50`,

	"host auth-events": `auth-events asks the host service for the finished SSH login attempts since a time and changes nothing.

- The host service may not read the log of the system, so the root helper does it: a locked-down process that systemd starts as root for this one read and that gives back only these fields, never a log line.
- Each attempt shows its time, user, address, the fingerprint of the key (for a key login), success and whether it was for root.
- --since takes a duration (90m, 6h) or an RFC 3339 time; the default is 24h and the most is 31 days. If more attempts follow, a warning says so.
- Root and administrators in the group qhost may read; run it without sudo. Without the root helper (set up by sudo qhost update migrate) the command says so.

Example:
  qhost host auth-events --since 6h`,

	"host ssh-keys": `ssh-keys asks the host service for the fingerprints of the SSH keys in the authorized_keys files of all local users and changes nothing.

- Those files are readable by their owners and root only, so the root helper reads them and gives back the user and fingerprint of each key, never the key itself.
- A user whose file cannot be read safely, such as one behind a link, is named in a warning.
- Root and administrators in the group qhost may read; run it without sudo.

Example:
  qhost host ssh-keys`,

	"host security": `The host service looks every minute for logins from an address it does not know, bursts of failed logins, logins as root, new administrators, new SSH keys and newly opened ports.

- The first look on a host only learns what is there and raises no alarm.
- show lists what was found, newest first, with time, kind, user, address, detail and whether the origin of a login from a new address is known now; --limit takes 1 to 1000.
- Below an open suspicion of a break-in, countermeasure names each proposal that Qatlas Host made for it with ID and state, countermeasure-missing what it did not propose and why. Apply one with sudo qhost host apply --proposal <id>; clear <id> <reason> closes the suspicion and withdraws the open ones.
- Once a day the programs are compared with their packages: program-changed names a file that differs, program-check the last comparison. It finds the usual changes, not every attack, since root can change the checksums too. accept <id> marks a finding as known and needs sudo.
- With the software recipe aide, all system files are compared with a stored state once a day: system-files-changed names what neither an update nor Qatlas Host changed, file-check the last run. accept takes a file (f12) or a group (g3). The stored state lies on this host, so root can change it too.
- known <address> marks a client address as a known origin, so that a later login from it is no longer a new origin. It needs sudo; show needs no sudo for an administrator in the group qhost.

Example:
  qhost host security show --limit 20`,

	"host security reaction": `With the automatic reaction on, Qatlas Host ends the login of a suspicion of a break-in and blocks its address for a while, at once and without asking. It is off until you switch it on.

- on [--duration <time>] switches it on or changes how long an address is blocked, from 1m to 24h, at first 1h. off switches it off. Both need sudo and ask first; show needs no sudo for an administrator in the group qhost.
- It never hits an address marked as known and answers at most 10 suspicions in an hour. Accounts and SSH keys wait for you as proposals.
- It can lock you out too, for example after many mistyped passwords. Mark your own addresses first with sudo qhost host security known <address>.
- The block ends by itself. sudo qhost host undo <id> lifts it before; host security show names the change.

Example:
  sudo qhost host security reaction on --duration 2h`,

	"host security reaction on": `on lets Qatlas Host end the login of a suspicion and block its address without asking. It needs sudo.

- --duration is how long an address is blocked: a number with the unit s, m or h, from 1m to 24h. Without it the time stays as it was set before, at first 1 hour.
- It says what Qatlas Host then does by itself and asks; --confirm skips the question. This can lock you out too, so mark your own addresses as known first.
- sudo qhost host undo takes the change back.

Example:
  sudo qhost host security reaction on --duration 2h`,

	"host security reaction off": `off lets Qatlas Host only report a suspicion and propose what to do. It needs sudo.

- Blocks that stand end at their time.
- It asks; --confirm skips the question. sudo qhost host undo takes the change back.

Example:
  sudo qhost host security reaction off`,

	"host security accept": `accept marks one finding of show as known. It needs sudo.

- A number, such as 12, names a changed program file or a new program that starts by itself.
- For changed system files the ID is that of one file, such as f12, or of a whole group, such as g3. accept takes exactly what the last run of the check saw into the stored state.
- A file that changed again since then stays open and gets a new ID with the next run.

Example:
  sudo qhost host security accept g3`,

	"host security check": `check compares the programs, libraries and kernel modules of the host with the checksums of their packages now. It needs sudo.

- The same comparison runs by itself once a day, a while after the updates of the schedule. It changes nothing on the host.
- It finds the usual changes, not every attack: who has the rights of root can change the checksums of the packages too.
- It never runs beside a backup, a deployment in the maintenance window or the updates of the host, and it waits while packages are being installed.
- check does not wait for the end. state is started, waiting when an earlier start still waits for its turn, or running when a run is under way; then no second one starts.

Example:
  sudo qhost host security check`,

	"host security check-files": `check-files looks for changed system files with AIDE now. It needs sudo and the software recipe aide.

- The same runs by itself once a day. The first run makes the stored state and reports nothing.
- What an update of packages or Qatlas Host itself changed goes into the stored state without a message. Any other change stays open until accept takes it over.
- The stored state lies on this host: who has the rights of root can change it too.
- It never runs beside another heavy task and waits while packages are being installed. It does not wait for the end; state is started, waiting or running as with check.

Example:
  sudo qhost host security check-files`,

	"host usage": `usage asks the host service for the current load and changes nothing.

- It shows cpu_percent, load_* (average of 1, 5 and 15 minutes), memory_* and swap_* in bytes, and each real file system once as filesystem.<n>.
- network_* is the traffic of the real network interfaces in bytes per second, a short sample taken during the CPU measurement. Each GPU is listed once as gpu.<n> with its name, utilization_percent and memory_* in bytes where it reports them.
- Pseudo and overlay file systems, one that does not answer within a second and a value the host does not provide are left out.
- Root and administrators in the group qhost may read; run it without sudo.

Example:
  qhost host usage`,

	"host usage-history": `usage-history asks the host service for the history of the load it keeps and changes nothing.

- --from and --to take a duration back from now (90m, 6h) or an RFC 3339 time; the default period is the last hour.
- --resolution is auto (default), raw, minute or hour; --metric selects series and may repeat: cpu_percent, load_one, memory_used_bytes, swap_used_bytes, filesystem_used_bytes.
- The text shows per series the points and the lowest, mean and highest value; --output json lists every point. Times with no measurement are missing, never filled.
- It is an error when the history is off or its database cannot be opened. Run it without sudo.

Example:
  qhost host usage-history --from 6h --metric cpu_percent`,

	"host usage-history-settings": `The host service keeps the history of the host load in three resolutions: raw values every 10 seconds, minutes and hours.

- Defaults are 24h raw, 7d minutes and 365d hours; allowed are 1h to 7d, 1d to 90d and 7d to 1825d. A coarser one is kept at least as long as the finer one.
- Turned off, the service neither measures nor writes; what exists is deleted when older than its retention. A shorter retention deletes the surplus at the next hourly pruning.
- set needs sudo; show needs no sudo for an administrator in the group qhost.

Example:
  qhost host usage-history-settings show`,

	"host resource-alerts": `resource-alerts shows the scarce resources the host service reports as active now and changes nothing.

- Disk space and inodes per file system, memory with swap and the CPU load, each at warning or critical; and a disk forecast to fill up within the horizon.
- Each line has the kind, the mount, the level, since when it stands, the last value (percent; times the cores for the load; days until full for a forecast) and the threshold of its level.
- When the settings file cannot be used, the watch does not run and the command says so. It needs no sudo for an administrator in the group qhost.

Example:
  qhost host resource-alerts`,

	"host resource-alert-settings": `The host service measures every 10 seconds and reports disk space and inodes per file system, memory with swap and the CPU load against a warning and a critical threshold.

- A value must stay beyond a threshold for the hold time before the level applies, and below it for as long before it ends. Defaults: disk and inodes 85% and 95% for 5m, memory 90% and 95% for 10m, load 1.5 and 2 times the cores for 15m.
- Critical goes at once to every channel of the host, a warning through the collection of the channels, and the end of a situation removes the earlier messages from a collection not yet sent.
- The disk forecast reads the hourly history and warns when a disk is estimated to be full in fewer days than the horizon (default 7, 1 to 90); it needs two days of history and does nothing while the history is off.
- set needs sudo; show needs no sudo for an administrator in the group qhost. The running service follows a change at once.

Example:
  qhost host resource-alert-settings show`,
}
