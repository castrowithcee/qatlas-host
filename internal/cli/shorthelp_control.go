package cli

// controlShortHelp is the short form of the commands about control stations.
var controlShortHelp = map[string]string{
	"control": `A control station reaches this host over SSH as an account without a shell: qhost-control for the role read, qhost-control-propose for the role propose. Its key allows one forced command that answers a fixed list of questions and can swap the key of that station in its own line, nothing else. The role comes from the account alone.

- list shows the stations with role and latest request; no sudo.
- invite prints a token, once, that a control station pastes to couple with this host; it needs root.
- remove ends the access of a station; permission lets it run fixed actions without an approval; these and stacks-access need root.
- redeem takes the token of another host and couples this host to it; it needs root and asks for the token without echo.
- hosts shows the hosts this host is coupled to with state, version, load, alerts, last backup, open updates and stacks; it needs the purpose area control (sudo qhost area on control) and no sudo for administrators.
- rekey swaps the key of this host on every coupled host without a new token; backup-keys shows the kept backup keys of the coupled hosts, also of a lost one; both need root.
- group sorts the coupled hosts into named groups; route sets how a host is reached, directly or over qrelay; both need root.
- propose, proposals and withdraw send a coupled host a proposal, list the sent ones and take one back; no sudo.
- Every request is in the action log with the id of the station.

Examples:
  qhost control list
  sudo qhost control remove office`,

	"control list": `list shows each control station of both key files with its id, role, the fingerprint of its key and the time of its latest request, or never. keeps_backup_keys says whether the station keeps the keys of the backup targets of this host; to change that, remove it and invite it again. The key itself is never shown.

Example:
  qhost control list --output json`,

	"control invite": `invite runs the action control.invite of host apply as root and prints a token, once: the address, SSH port and host key fingerprint of this host, the id and role of the station, the end and the private key of a single-use login. The public part of that key goes into the key file of the account of the role; it can only register the permanent key of the station until the end time.

- --role read (the default) lets the station ask for the status, load, alerts, last backup, open updates and stacks. --role propose also lets it send proposals, which change nothing until an administrator of this host applies them.
- --own-server, only with --role propose: the station runs the groups of actions of qhost control permission without an approval, or only those named (--own-server=<group>,<group>). Whoever takes over that station can do all of this on this host. An earlier release on the station refuses the token.
- --expires sets the lifetime (default 1h, at most 24h); --id the id of the station; --address what the station connects to.
- The station also keeps the backup keys of this host, without access to the targets; --keep-backup-keys=false leaves that out.
- The token is not stored or logged; invite again if it is lost.
- Without --confirm it shows the sentence and the exact commands and changes nothing (exit code 2).
- sudo qhost host undo <journal-id> takes the invitation back. An agent cannot run invite.

Example:
  sudo qhost control invite --id office --expires 30m --confirm
  sudo qhost control invite --id desk --role propose --own-server --confirm`,

	"control stacks-access": `stacks-access shows or switches whether a deploy service answers control stations about its stacks. The deploy service of the system engine and the instance of an administrator always answer; the instance of any other user answers only after on, and until then no control station learns that it exists.

- A station sees name, engine, state, versions, update within the update rule, and result and time of the last run; no path, image, log or error text.
- Without an argument it shows the setting and needs no sudo for an administrator; on and off need root.
- Without --confirm on and off say what changes and change nothing (exit code 2).

Examples:
  qhost control stacks-access --engine rootless:alice
  sudo qhost control stacks-access on --engine rootless:alice --confirm`,

	"control remove": `remove runs the action control.remove of host apply as root: it deletes the lines of the station from the key file that holds it, that of the account qhost-control or qhost-control-propose, so its key is not accepted any more, also not in an open session. Other lines stay. Its permissions are removed too.

- Without --confirm it shows the sentence and the exact commands and changes nothing (exit code 2).
- An id that is in neither file changes nothing.
- The journal keeps the previous file; sudo qhost host undo <journal-id> brings the station back, without permissions.

Example:
  sudo qhost control remove office --confirm`,

	"control permission": `A permission lets one control station of the role propose run a group of fixed actions on this host without an approval. A host allows nothing until an administrator adds a permission. The groups:

- services: service.restart
- updates: packages.refresh, packages.upgrade, packages.upgrade-security
- recipes: recipe.install, recipe.configure, for recipes without a secret that change neither the firewall, a VPN nor bans
- profiles: profile.receive, which assigns a profile and matches updates, recipes and areas to it, also without the group recipes, and never admin, ssh or firewall
- stacks: stack.restart, container.restart, update.check, update.run, on the stacks of the system engine

Administrators, users, SSH keys and settings, the firewall, the VPN, secrets, control stations, free commands and the restart of the host are in no group and always need an approval.

- A permission holds for one key of the station: after a swap of its key, or when it is removed and invited again, it has none.
- list needs no sudo for administrators; add and remove need root and are for a person.

Examples:
  qhost control permission list
  sudo qhost control permission add desk services --key SHA256:... --expires 2030-12-31 --confirm
  sudo qhost control permission remove desk services --confirm`,

	"control permission list": `list shows each permission with the station, the group, its actions, the last day and the state. Only valid allows anything; invited waits for the station to redeem its invitation, expired is past its last day, key-changed means the station holds another key now, not-coupled that no station of the role propose has the id.

- A permission that is not valid stays listed until it is removed or added again.
- A file that is damaged or that others than root can write allows nothing; list then fails and says why.

Example:
  qhost control permission list --output json`,

	"control permission add": `add runs the action control.permission-add of host apply as root: the station may run the actions of the group without an approval from its next order on.

- The station must have the role propose.
- --key is the fingerprint of its key and is required. Take it from the control station (station_key of qhost control allowed there), not from qhost control list on this host. If this host holds another key, nothing changes.
- --expires is the last day as YYYY-MM-DD (UTC); without it the permission holds until it is removed. Adding it again replaces the last day and the key.
- Without --confirm it shows the sentence and the exact commands and changes nothing (exit code 2).
- sudo qhost host undo <journal-id> takes it back while the permissions are unchanged since.
- An agent cannot run it.

Example:
  sudo qhost control permission add desk services --key SHA256:... --confirm`,

	"control permission remove": `remove runs the action control.permission-remove of host apply as root: the next order of the station needs an approval again. An action that runs already ends as usual.

- Without --confirm it shows the sentence and the exact commands and changes nothing (exit code 2).
- To end the access of the station as a whole, use sudo qhost control remove <id>.

Example:
  sudo qhost control permission remove desk services --confirm`,
}
