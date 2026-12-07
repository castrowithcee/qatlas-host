package cli

// controlShortHelp is the short form of the commands about control stations.
var controlShortHelp = map[string]string{
	"control": `A control station reaches this host over SSH as the account qhost-control, which has no shell. Its key allows one forced command that answers a fixed list of read questions and nothing else.

- list shows the stations of the key file and their latest request; it needs no sudo for administrators.
- remove ends the access of a station at once and needs root.
- Every request is in the action log with the id of the station.

Examples:
  qhost control list
  sudo qhost control remove office`,

	"control list": `list shows each control station of the key file with its id, role, the fingerprint of its key and the time of its latest request, or never. The key itself is never shown.

Example:
  qhost control list --output json`,

	"control remove": `remove runs the action control.remove of host apply as root: it deletes the lines of the station from the key file of the account qhost-control, so its key is not accepted any more, also not in an open session. Other lines stay.

- Without --confirm it shows the sentence and the exact commands and changes nothing (exit code 2).
- An id that is not in the file changes nothing.
- The journal keeps the previous file; sudo qhost host undo <journal-id> brings the station back.

Example:
  sudo qhost control remove office --confirm`,
}
