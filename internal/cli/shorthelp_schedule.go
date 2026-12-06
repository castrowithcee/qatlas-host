package cli

// scheduleShortHelp is the short form of the commands about the schedule of the host.
var scheduleShortHelp = map[string]string{
	"schedule": `The schedule of the host has one anchor time for every planned task, in the order backup, deployment, updates of the host, one gap apart (2h by default).

- The backup lies at the anchor, the deployment one gap later and the updates of the host two gaps later; the weekdays apply to all of them.
- The deployment place is the maintenance window of the host, with its duration; deploy services read only that window.
- A place without a task shows 'not set up yet'.
- show prints the places; set changes the anchor, gap, weekdays, duration or zone and needs sudo. 'sudo qhost window set --start' moves the anchor so the deployment lies at that time.

Example:
  qhost schedule show`,

	"schedule show": `show prints one line per place: start, weekdays, duration, time zone, gap and what the place is used for.

- Without the schedule file it is derived from the host window, so a host keeps its deployment time.
- Reading the file needs an administrator in the group qhost, or sudo.

Example:
  qhost schedule show`,

	"schedule set": `set replaces the parts of the schedule given as flags and keeps the others.

- --anchor HH:MM is the start of the backup place, --gap such as 2h or 90m from 15m to 8h, --days weekday names or daily, --duration the length of the deployment place, --zone local or an IANA name.
- It writes the schedule file and, in the same step, the host window of the deployment place.
- It needs sudo.

Example:
  sudo qhost schedule set --anchor 01:30 --gap 90m`,
}
