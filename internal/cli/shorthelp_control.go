package cli

// controlShortHelp is the short form of the commands about control stations.
var controlShortHelp = map[string]string{
	"control": `A control station reaches this host over SSH as the account qhost-control, which has no shell. Its key allows one forced command that answers a fixed list of read questions and nothing else.

- list shows the stations of the key file and their latest request; it needs no sudo for administrators.
- invite prints a token, once, that a control station pastes to couple with this host; it needs root.
- remove ends the access of a station at once and needs root.
- Every request is in the action log with the id of the station.

Examples:
  qhost control list
  sudo qhost control remove office`,

	"control list": `list shows each control station of the key file with its id, role, the fingerprint of its key and the time of its latest request, or never. The key itself is never shown.

Example:
  qhost control list --output json`,

	"control invite": `invite runs the action control.invite of host apply as root and prints a token, once. The token holds the address and SSH port of this host, its host key fingerprint, the id and role (read) the station gets, the end of the invitation and the private key of a single-use login. The public part of that key goes into the key file of the account qhost-control; it can only register the permanent key of the station, and sshd refuses it after the end time.

- --expires sets the lifetime (default 1h, at most 24h); --id the id of the station; --address what the station connects to.
- The token is not stored or logged and cannot be shown again; invite again if it is lost.
- Without --confirm it shows the sentence and the exact commands and changes nothing (exit code 2).
- The journal keeps the previous file; sudo qhost host undo <journal-id> takes the invitation back.
- An agent cannot run it.

Example:
  sudo qhost control invite --id office --expires 30m --confirm`,

	"control remove": `remove runs the action control.remove of host apply as root: it deletes the lines of the station from the key file of the account qhost-control, so its key is not accepted any more, also not in an open session. Other lines stay.

- Without --confirm it shows the sentence and the exact commands and changes nothing (exit code 2).
- An id that is not in the file changes nothing.
- The journal keeps the previous file; sudo qhost host undo <journal-id> brings the station back.

Example:
  sudo qhost control remove office --confirm`,
}
