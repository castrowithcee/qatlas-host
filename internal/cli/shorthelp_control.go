package cli

// controlShortHelp is the short form of the commands about control stations.
var controlShortHelp = map[string]string{
	"control": `A control station reaches this host over SSH as an account without a shell: qhost-control for the role read, qhost-control-propose for the role propose. Its key allows one forced command that answers a fixed list of questions and can swap the key of that station in its own line, nothing else. The role comes from the account alone.

- list shows the stations with their role and latest request; it needs no sudo for administrators.
- invite prints a token, once, that a control station pastes to couple with this host; it needs root.
- remove ends the access of a station; it and stacks-access need root.
- redeem takes the token of another host and couples this host to it; it needs root and asks for the token without echo.
- hosts shows the hosts this host is coupled to with state, version, load, alerts, last backup, open updates and stacks; it needs the purpose area control (sudo qhost area on control) and no sudo for administrators.
- rekey swaps the key of this host on every coupled host without a new token; backup-keys shows the kept backup keys of the coupled hosts, also of a lost one; both need root.
- group puts the coupled hosts into named groups that only order the list; route sets how a host is reached, directly or over qrelay. Both need root.
- propose, proposals and withdraw send a coupled host a proposal, list the sent ones and take one back; no sudo.
- Every request is in the action log with the id of the station.

Examples:
  qhost control list
  sudo qhost control remove office`,

	"control list": `list shows each control station of both key files with its id, role, the fingerprint of its key and the time of its latest request, or never. keeps_backup_keys says whether the station keeps the keys of the backup targets of this host; to change that, remove it and invite it again. The key itself is never shown.

Example:
  qhost control list --output json`,

	"control invite": `invite runs the action control.invite of host apply as root and prints a token, once. The token holds the address and SSH port of this host, its host key fingerprint, the id and role the station gets, the end of the invitation and the private key of a single-use login. The public part of that key goes into the key file of the account of the role, qhost-control or qhost-control-propose; it can only register the permanent key of the station, and sshd refuses it after the end time.

- --role read (the default) lets the station ask for the status, load, alerts, last backup, open updates and stacks of this host. --role propose also lets it send proposals of the kind host-change, list its own and withdraw them; they change nothing until an administrator of this host applies them.
- --expires sets the lifetime (default 1h, at most 24h); --id the id of the station; --address what the station connects to.
- The station also keeps the backup keys of this host, without access to the targets; --keep-backup-keys=false leaves that out. For existing targets run sudo qhost backup target keep-keys after the coupling.
- The token is not stored or logged and cannot be shown again; invite again if it is lost.
- Without --confirm it shows the sentence and the exact commands and changes nothing (exit code 2).
- The journal keeps the previous file; sudo qhost host undo <journal-id> takes the invitation back.
- An agent cannot run it.

Example:
  sudo qhost control invite --id office --expires 30m --confirm
  sudo qhost control invite --id desk --role propose --confirm`,

	"control stacks-access": `stacks-access shows or switches whether a deploy service answers control stations about its stacks. The deploy service of the system engine and the instance of an administrator always answer; the instance of any other user answers only after on, and until then no control station learns that it exists.

- A station sees name, engine, state, versions, update within the update rule, and result and time of the last run; no path, image, log or error text.
- Without an argument it shows the setting and needs no sudo for an administrator; on and off need root.
- Without --confirm on and off say what changes and change nothing (exit code 2).

Examples:
  qhost control stacks-access --engine rootless:alice
  sudo qhost control stacks-access on --engine rootless:alice --confirm`,

	"control remove": `remove runs the action control.remove of host apply as root: it deletes the lines of the station from the key file that holds it, that of the account qhost-control or qhost-control-propose, so its key is not accepted any more, also not in an open session. Other lines stay.

- Without --confirm it shows the sentence and the exact commands and changes nothing (exit code 2).
- An id that is in neither file changes nothing.
- The journal keeps the previous file; sudo qhost host undo <journal-id> brings the station back.

Example:
  sudo qhost control remove office --confirm`,
}
