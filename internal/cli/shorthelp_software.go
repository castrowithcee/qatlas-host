package cli

// softwareShortHelp is the short form of the commands under 'software'.
var softwareShortHelp = map[string]string{
	"software": `A recipe installs and sets up one tool from fixed steps built into qhost: packages, files from a template, a service and a check. A recipe runs no script.

- list, show and bans read the host live and change nothing (bans lists the addresses fail2ban blocks, read through the root helper); only root and the administrators of the group qhost may use them.
- install, configure, remove, take-over and unban change the host as root. Each shows the sentence and the exact commands first and changes nothing without --confirm (exit code 2).
- A tool that is already there stays as it is until you take it over; remove deletes only the packages qhost installed.
- Every change is a journal entry that sudo qhost host undo takes back. A secret setting cannot be given on the command line yet. See 'qhost help software-recipes'.

Example:
  qhost software list`,

	"software unban": `unban lifts the ban of one address in one jail of fail2ban, as root.

- Take the jail and the address from 'qhost software bans'. Without --confirm it shows the sentence and the exact command and changes nothing (exit code 2).
- A host without fail2ban, a jail it does not know and an address that is not banned there are refused with a message.
- It is a journal entry: sudo qhost host undo bans the address again, for the full ban time of the jail.

Example:
  sudo qhost software unban sshd 192.0.2.7 --confirm`,

	"software bans": `bans asks the host service for the addresses the blocking tools block now, today fail2ban, and changes nothing.

- The socket of fail2ban is open to root only, so the root helper reads it and gives back the tool, jail, address and times, never a line of fail2ban.
- A ban without an end has no time in the column Until. A tool that is not installed or not running, or a jail or line that cannot be read safely, is named in a warning.
- Root and administrators in the group qhost may read; run it without sudo.

Example:
  qhost software bans`,
}
