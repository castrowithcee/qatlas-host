package cli

// securityShortHelp is the short form of the commands under 'security'.
var securityShortHelp = map[string]string{
	"security": `The security commands assess the host.

- assess lists the findings by urgency with why each matters and how to fix it, the accepted findings and a score. It changes nothing.
- Only root and the administrators of the group qhost may use it.

Example:
  qhost security assess`,

	"security assess": `assess checks SSH, the firewall, ports and container ports, updates, the tool that bans attackers, administrators and sudo, and changes nothing.

- Each finding is critical, important or a note, with an ID, a sentence on why it matters and, where qhost can fix it, the action for 'sudo qhost host apply'.
- Accept a finding on purpose with the action security.accept <id> <reason>; it is then listed as accepted and does not count. security.unaccept takes it back.
- The score (100 for no open finding) comes from the open findings and is always shown with the list.
- Checks that need root say needs-root without it; sudo qhost security assess checks everything. The report names the time and whether root checked.

Example:
  sudo qhost security assess`,
}
