package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(120, helptopics.Topic{Name: "maintenance-window", Short: "The maintenance window: one window for the host, an own one per deploy service, where it is kept and how a change reaches the services", Text: maintenanceWindowShort, Full: maintenanceWindowTopic})
}

const maintenanceWindowTopic = `In the maintenance window every deploy service asks the registries for the versions of its stacks and updates the stacks in automatic mode (see qhost window --help). It updates them in name order, one after another: each update waits for the run before and for the host to calm down, as every run does (see qhost help runs). A stack whose check failed for a transient reason (the registry limits requests, cannot be reached, does not answer in time or reports a server error) is asked again after the others, with a wait that starts at one minute, doubles up to 15 minutes and is longer when the registry asks for it, as long as the window is open, also when the whole check ran into its timeout. A stack whose check still failed when the repeats end sends the notification check-failed (qhost help notifications). Once a run of the window ends not-ready, the window begins no further stack until it opens again, and once it has closed nothing new begins. One window is set for the whole host and applies to every deploy service, the one of the system engine and the instance of each rootless engine. A service can have an own window instead and can follow the host again.

Heavy tasks one after another: the work of the windows of all deploy services of a host runs one after another, never at the same time, also when they open at the same time. Before it begins, the work of an opening waits until no other heavy task of the host runs, then each update still waits for the host to calm down as above. The order among several waiting services is not fixed. It waits at most until its window closes; then it begins all the same, and the service log says what it waited for. While it waits, qhost window show and qhost status name what it waits for in waiting_for and window_waiting_for: window (the window of another deploy service), backup, host-update or other. The others are never named in more detail, and a service learns nothing else about them. Any local process can hold the turn, so a turn never holds the work of a window past the end of that window. A deploy service of an earlier release does not wait for the others.

Where it is kept:
- The host window is the file /etc/qhost-deploy/window.json, owned by root, mode 0644, in the folder of the settings every deploy service reads (owned by root, mode 0755), so every service can read it; that folder never holds a secret, because every local user can read it. It holds the format number (schema), days, start, duration and zone, with the same values as qhost window set. Only the client running under sudo writes it, through qhost window set or the approval of a proposal; no service writes it or reaches another service for it. Nobody edits it by hand; a file that is damaged, or has a format number this version does not read, is never overwritten (see qhost help troubleshooting), and neither is a folder that is not owned by root, that others can write or that a service cannot enter.
- The own window of a service is kept in the state of that service and marked as own.
- Which window applies to a service: its own, else the host window, else the default, every day at 03:00 for 2 hours in the local time zone.

Commands:
- sudo qhost window set [--days D] [--start HH:MM] [--duration T] [--zone Z]: change the host window; the parts left out keep their value. The first time, when the host has no file, the window the system deploy service kept before the host window existed becomes the starting point and the first content of the file.
- sudo qhost window set --engine <id> ...: set the own window of the deploy service of that engine (system or rootless:<user>), starting from the window that applies to it.
- sudo qhost window reset --engine <id>: remove the own window, so the service follows the host window again.
- qhost window show: one line per deploy service with the engine, the origin (host or own), the window, whether it is open, when it opens next and a warning. With --output json every line has the fields engine, origin, days, start, duration, zone, open, open_until, next_opening, last_run, running, waiting_for and warning.

A window the system deploy service kept before the host window existed becomes the host window once, when the host has no file: sudo qhost update does that before it restarts the instances for rootless engines, and so does the setup of such an instance (sudo qhost deploy-service setup --rootless <user>), so an instance follows that window from its first start. If this fails, the command warns on standard error and goes on; sudo qhost window set then writes the file. The service itself cannot write /etc.

A running service looks at the host file every few seconds and follows a change without a restart. If the file is missing, the service uses the default window (or the window it kept before). If the file cannot be read or is malformed, the service does not stop: it uses the default window, shows a warning in qhost window show and logs it once, until the file is fixed or removed. A service with an own window is not affected.

sudo qhost uninstall --purge removes the file with its folder /etc/qhost-deploy; without --purge both stay.
`
