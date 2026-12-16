package cli

// controlShortHelp is the short form of the commands about control stations.
var controlShortHelp = map[string]string{
	"control": `A control station reaches this host over SSH as an account without a shell: qhost-control for the role read, qhost-control-propose for the role propose. Its key allows one forced command that answers a fixed list of questions and can swap the key of that station in its own line, nothing else. The role comes from the account alone.

- list shows the stations with their role and latest request; it needs no sudo for administrators.
- invite prints a token, once, that a control station pastes to couple with this host; it needs root.
- remove ends the access of a station at once and needs root.
- redeem takes the token of another host and couples this host to it; it needs root and asks for the token without echo.
- hosts shows the hosts this host is coupled to with state, version, load, alerts, last backup and open updates; it needs the purpose area control (sudo qhost area on control) and no sudo for administrators.
- rekey swaps the key of this host on every coupled host without a new token; backup-keys shows the kept backup keys of the coupled hosts, also of a lost one; both need root.
- group set, group clear and group rename put the coupled hosts into named groups that only order the list of hosts and grant nothing; they need root.
- propose, proposals and withdraw send a coupled host a proposal, list the sent ones and take one back; no sudo.
- Every request is in the action log with the id of the station.

Examples:
  qhost control list
  sudo qhost control remove office`,

	"control list": `list shows each control station of both key files with its id, role, the fingerprint of its key and the time of its latest request, or never. keeps_backup_keys says whether the station keeps the keys of the backup targets of this host; to change that, remove it and invite it again. The key itself is never shown.

Example:
  qhost control list --output json`,

	"control invite": `invite runs the action control.invite of host apply as root and prints a token, once. The token holds the address and SSH port of this host, its host key fingerprint, the id and role the station gets, the end of the invitation and the private key of a single-use login. The public part of that key goes into the key file of the account of the role, qhost-control or qhost-control-propose; it can only register the permanent key of the station, and sshd refuses it after the end time.

- --role read (the default) lets the station ask for the status, load, alerts, last backup and open updates of this host. --role propose also lets it send proposals of the kind host-change, list its own and withdraw them; they change nothing until an administrator of this host applies them.
- --expires sets the lifetime (default 1h, at most 24h); --id the id of the station; --address what the station connects to.
- The station also keeps the backup keys of this host, without access to the targets; --keep-backup-keys=false leaves that out. For existing targets run sudo qhost backup target keep-keys after the coupling.
- The token is not stored or logged and cannot be shown again; invite again if it is lost.
- Without --confirm it shows the sentence and the exact commands and changes nothing (exit code 2).
- The journal keeps the previous file; sudo qhost host undo <journal-id> takes the invitation back.
- An agent cannot run it.

Example:
  sudo qhost control invite --id office --expires 30m --confirm
  sudo qhost control invite --id desk --role propose --confirm`,

	"control hosts": `hosts shows each host this host is coupled to: its state (reachable, unreachable with the reason, or not checked yet), version, CPU, memory and disk of / in percent, and the time of the latest query. Alerts lists the processes the host ended for lack of memory in the last 24 hours with time, program and service, or none, and shows not available for a host that does not answer the question. Last backup shows off, none yet, or the time of the last run with ok, failed or incomplete (and too old when it is overdue). Open updates shows the number, how many are security updates and whether a restart is needed, or unsupported. Both show not available for a host that does not answer the question. Backup keys shows how many keys of its backup targets are kept here and which are open (run sudo qhost backup target keep-keys there), or off.

- While the purpose area control is on, the host service logs in to each host over SSH every 5 minutes and sends the fixed read questions only. With the area off it asks nobody.
- --refresh asks the hosts now and waits up to 30 seconds.
- key_swap is open for a host that does not hold the current key of this host yet; the host service moves it at its next contact.
- group is the group of the host on this control station. Rows are ordered by group, hosts without one last. --group <name> shows one group; --group "" shows the hosts without a group.
- The host key must match the pairing; a changed key stops the query before anything is sent.

Examples:
  qhost control hosts
  qhost control hosts --refresh --output json
  qhost control hosts --group Family`,

	"control backup-keys": `backup-keys shows in plain text the keys of the backup targets that this host keeps of its coupled hosts, so that the backups can still be read when such a host is lost. Hosts that are no longer coupled and targets that are gone there are shown as well.

- --host shows one host, named as qhost control hosts names it or did when the key was kept.
- If a target had several keys, the newest stands first. Neither the address of a repository nor the access to it is kept.
- A key is kept only when the invitation of the other host allowed it; backup_keys of qhost control hosts shows which are.
- The action log records that the keys were shown, never a key. An agent cannot run it.

Example:
  sudo qhost control backup-keys --host 203.0.113.7`,

	"control group": `group sorts the hosts this host is coupled to into named groups, for example by owner. A group only orders the list on this control station: it is never sent to a host, shows nowhere else and grants no right. A group exists as long as a host belongs to it.

- set puts hosts into a group, clear takes them out, rename gives a group a new name; all need root and change nothing on a host, so they ask for no confirmation.
- Hosts are named as the column name of qhost control hosts shows them.
- The action log records the change as control.group, without host or group name.

Examples:
  sudo qhost control group set Family --host 203.0.113.7 --host 203.0.113.8
  sudo qhost control group rename Family Friends
  sudo qhost control group clear --host 203.0.113.7`,

	"control group set": `set puts each host named with --host into the group; a group that does not exist is made, and a host in another group moves. The name has 1 to 40 characters, none a control character; space at its ends is cut. If a host is not coupled, nothing changes.

Example:
  sudo qhost control group set Family --host 203.0.113.7 --host 203.0.113.8`,

	"control group clear": `clear takes each host named with --host out of its group. A group without a host is gone.

Example:
  sudo qhost control group clear --host 203.0.113.7`,

	"control group rename": `rename gives the group <old> the name <new> for all its hosts. It is refused if no host belongs to <old> or if another group already has the name <new>.

Example:
  sudo qhost control group rename Family Friends`,

	"control redeem": `redeem couples this host to the host that made a token. Paste the token at the prompt (not shown), or pipe it in with --stdin; it is never an argument. The host service checks the form and the end of the token, then connects with the single-use key of the token as the account of its role (qhost-control or qhost-control-propose) and accepts only the host key named in the token. If the key differs, nothing is sent and both fingerprints are shown. Otherwise it sends the public key of this host and a second one for the backup keys, and only when the other host registered it, it keeps the pairing (address, port, host key, id, role, time; no secret).

- The token works once and for a short time: after use, expiry or removal, make a new one on the other host.
- If no clear answer arrives after the key was sent, the other host may be paired: check it with qhost control list there.
- When the invitation allows it, this host keeps the keys of the backup targets of the other host, for the day that host is lost; keeps_backup_keys in the result says whether it does.
- The result is in the action log of this host with the id, never the token.
- An agent cannot run it.

Example:
  sudo qhost control redeem`,

	"control remove": `remove runs the action control.remove of host apply as root: it deletes the lines of the station from the key file that holds it, that of the account qhost-control or qhost-control-propose, so its key is not accepted any more, also not in an open session. Other lines stay.

- Without --confirm it shows the sentence and the exact commands and changes nothing (exit code 2).
- An id that is in neither file changes nothing.
- The journal keeps the previous file; sudo qhost host undo <journal-id> brings the station back.

Example:
  sudo qhost control remove office --confirm`,

	"control rekey": `rekey makes a new SSH key for this host as a control station, saves it first and keeps the old one. It then logs in to each coupled host with the old key, checks the host key against the pairing and sends only the public half of the new key. The host puts the new key in place of the old one in the line of this station; this host confirms with a login with the new key.

- A host that is not reached or does not confirm stays open and keeps accepting the old key until it is moved: at its next contact while the purpose area control is on, or by the next rekey.
- The output names each host with its result, the reason and the next step.
- An old key is deleted once no host holds it. Both sides log the swap with the id of the station, never a key.
- Without --confirm it shows what it will do and changes nothing (exit code 2).
- Lost key or someone else may have it: rekey does not help, since whoever has the old key could swap it too. On each host remove the station with sudo qhost control remove <id>, make a new token there with sudo qhost control invite and redeem it here.

Example:
  sudo qhost control rekey --confirm`,

	"control propose": `propose sends a proposal from this host, as a control station, to a host it is coupled to: updates installs all available updates, recipe installs a software recipe, restart-service restarts one service. Restarting the host itself cannot be proposed.

- Nothing changes on that host until an administrator there applies the proposal.
- If no clear answer comes back, the proposal may have arrived: look with qhost control proposals before you send it again.
- --reason says why, in at most 500 characters.
- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control), a pairing with the role propose, and no sudo for administrators.

Example:
  qhost control propose updates --host 198.51.100.7`,

	"control propose updates": `updates proposes to install all updates that are available on a coupled host when the proposal is applied.

- Nothing changes on that host until an administrator there applies the proposal.
- If no clear answer comes back, the proposal may have arrived: look with qhost control proposals before you send it again.
- --reason says why, in at most 500 characters.
- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control), a pairing with the role propose, and no sudo for administrators.

Example:
  qhost control propose updates --host 198.51.100.7 --reason "monthly maintenance"`,

	"control propose recipe": `recipe proposes to install a software recipe on a coupled host with its default settings. A recipe that needs settings or a secret is refused here; a name this host does not know is sent, since that host may know it.

- Nothing changes on that host until an administrator there applies the proposal.
- If no clear answer comes back, the proposal may have arrived: look with qhost control proposals before you send it again.
- --reason says why, in at most 500 characters.
- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control), a pairing with the role propose, and no sudo for administrators.

Example:
  qhost control propose recipe restic --host 198.51.100.7`,

	"control propose restart-service": `restart-service proposes to restart one service on a coupled host, named by its full unit name. It does not restart the host.

- Nothing changes on that host until an administrator there applies the proposal.
- If no clear answer comes back, the proposal may have arrived: look with qhost control proposals before you send it again.
- --reason says why, in at most 500 characters.
- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control), a pairing with the role propose, and no sudo for administrators.

Example:
  qhost control propose restart-service nginx.service --host 198.51.100.7`,

	"control proposals": `proposals lists the proposals this host sent to a coupled host, the newest first, with their state: open, approving, applied, failed, rejected with the reason in message, withdrawn, expired, or unknown for a state this version does not know. Why a change failed is shown on that host only.

- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control), a pairing with the role propose, and no sudo for administrators.
- The list always comes from that host; nothing of it is kept here.

Example:
  qhost control proposals --host 198.51.100.7 --output json`,

	"control withdraw": `withdraw closes an open proposal this host sent to a coupled host; qhost control proposals shows the ids. A proposal that is decided already stays as it is.

- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control), a pairing with the role propose, and no sudo for administrators.
- If no clear answer comes back, look with qhost control proposals.

Example:
  qhost control withdraw h-0123456789abcdef --host 198.51.100.7`,
}
