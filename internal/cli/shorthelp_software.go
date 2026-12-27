package cli

// softwareShortHelp is the short form of the commands under 'software'.
var softwareShortHelp = map[string]string{
	"software": `A recipe installs and sets up one tool from fixed steps built into qhost: packages or a signed release, files from a template, a service and a check. A recipe runs no script.

- list, show and bans read the host live and change nothing (bans lists the addresses fail2ban and CrowdSec block); only root and the administrators of the group qhost may use them.
- install, configure, correct, remove, take-over and unban change the host as root. Each shows the sentence and the exact commands first and changes nothing without --confirm (exit code 2).
- A tool that is already there stays as it is until you take it over; remove deletes only what qhost installed. install argus user=<name> puts Qatlas Argus into ~/.local of that user, by default of who confirms it.
- A release can correct a tool that is installed already: list and show then say available under correction. correct applies it with the stored settings, and nothing does so by itself.
- A file of a recipe changed by hand is never overwritten or removed silently: the change shows the difference and refuses until you repeat it with --replace-changed=<version>:<path>.
- install web-host proxy=<traefik|caddy> sets up Docker, that reverse proxy and fail2ban in this order, each as its own change: tools that are there are taken over, and if a step stops, the steps before it stay.
- Every change is a journal entry that sudo qhost host undo takes back. A secret setting cannot be given on the command line yet. See 'qhost help software-recipes'.

Example:
  qhost software list`,

	"software correct": `correct brings a tool that qhost leads to what this release of qhost sets up, as root.

- 'qhost software list' says available where there is something to correct; 'qhost software show <recipe>' says what changes and what restarts.
- It uses the stored settings; secret settings stay where they are. An image version that is higher already stays.
- Without --confirm it shows the corrections and the exact commands and changes nothing (exit code 2). An update of qhost never applies them by itself.
- It is a journal entry that sudo qhost host undo takes back.

Example:
  sudo qhost software correct example-tool --confirm`,

	"software unban": `unban lifts the ban of one address in fail2ban or CrowdSec, as root.

- Take the tool, the jail and the address from 'qhost software bans': fail2ban needs the jail and the address, crowdsec the address only. Without --confirm it shows the sentence and the exact command and changes nothing (exit code 2).
- For CrowdSec, cscli deletes every ban decision for exactly that address; a range is not lifted by qhost.
- A tool that is not there or not running, a jail fail2ban does not know and an address that is not banned are refused with a message.
- It is a journal entry: sudo qhost host undo bans the address again, in fail2ban for the full ban time of the jail, in CrowdSec for the time its ban had left.

Example:
  sudo qhost software unban fail2ban sshd 192.0.2.7 --confirm
  sudo qhost software unban crowdsec 192.0.2.7 --confirm`,

	"software bans": `bans asks the host service for the addresses fail2ban and CrowdSec block now and changes nothing.

- The socket of fail2ban is open to root only, so the root helper reads it and gives back the tool, jail, address and times, never a line of fail2ban.
- CrowdSec is read from its local API with the read key of qhost from the vault of the host service; the jail is the scenario, or cscli for a block made by hand, and the start is empty. Its shared block list is not listed.
- A ban without an end has no time in the column Until. A tool that is not installed, not running or without a read key for qhost, a host where both tools block, and anything that cannot be read safely are named in a warning.
- Root and administrators in the group qhost may read; run it without sudo.

Example:
  qhost software bans`,
}
