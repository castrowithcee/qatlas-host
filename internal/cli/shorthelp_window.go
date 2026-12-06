package cli

// windowShortHelp is the short form of the commands about the maintenance window.
var windowShortHelp = map[string]string{
	"window": `In the maintenance window the service asks the registries for the versions of every stack and updates the stacks in automatic mode, one after another in name order.

- One window is set for the whole host and shared by every deploy service, unless a service has an own one.
- The host window is the deployment place of the schedule (qhost schedule show): a change of the host window moves the anchor of the schedule so the deployment lies at the new start.
- show lists the window of every deploy service; set changes the host window, or with --engine the own window of one service; reset lets a service follow the host again.
- A stack whose check failed for a transient reason (the registry limits requests, cannot be reached, does not answer in time or reports a server error) is asked again after the others, with a wait from one minute up to 15 minutes, while the window is open; if it never succeeds, the event check-failed is sent.
- Nothing new begins once the window has closed, and after a run ends not-ready no further stack begins in this opening; what did not begin waits for the next window.
- show needs no sudo for an administrator in the group qhost; set and reset need sudo. See 'qhost help window'.

Example:
  qhost window show`,

	"window show": `show prints one line per deploy service: its engine, the origin of its window (host or own), the weekdays, the start time, the duration, the time zone and whether the window is open now.

- It also gives when the window opens next and when the work of an opening last began; the times are in the window's time zone.
- A warning names a host window file that cannot be used, in which case the default window applies.
- On a host with several deploy services it asks all of them.

Example:
  qhost window show`,

	"window set": `set replaces the parts of the window given as flags and keeps the others.

- Without --engine it changes the host window, written to /etc/qhost-deploy/window.json; running services follow within seconds, without a restart, and the anchor of the schedule moves so the deployment place lies at the new start. With --engine it sets the own window of that deploy service.
- --days takes weekday names separated by commas or daily, --start HH:MM on the 24-hour clock, --duration such as 2h or 1h30m from 1m to 12h, --zone local or an IANA name such as Europe/Berlin.
- The default window is daily at 03:00 for 2h, local time.
- It needs sudo. A host window is refused, with nothing written, when /etc/qhost-deploy is not owned by root.

Example:
  sudo qhost window set --start 02:30`,

	"window reset": `reset deletes the own window of the deploy service of the engine and lets it follow the host window again.

- --engine is required: system or rootless:<user>.
- If the host has no window, the default window applies. The host window itself is not touched.
- It needs sudo.

Example:
  sudo qhost window reset --engine system`,
}
