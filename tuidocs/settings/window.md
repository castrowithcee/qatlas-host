---
title: Maintenance window
order: 3
keywords: [maintenance window, schedule, anchor, gap, days, start, duration, time zone, host window, own window]
screens: ["settings/window", "title:title.window", "title:title.window.own", "title:title.window.ownset", "title:title.window.reset"]
---
# Maintenance window

This tab is the form of the host window, which every service without an own window follows. Above it stand the schedule of the host, the next opening, the last work and a warning, and each service with an own window or one that cannot be read.

The schedule has three places one gap apart: Backup at the anchor, Deployment (the host window) and Updates of the host. A place without a task says not set up yet. If the schedule cannot be read, for example without the group qhost, the tab says why and shows the host window as before.

- The fields are Days (daily or weekdays such as mon,thu), Start (HH:MM, the deployment), Duration (1m to 12h), Time zone (local or an IANA name), and with a readable schedule Anchor (HH:MM, the backup) and Gap (15m to 8h). Typing starts after down or a click into the form, or on {edit}.
- Start moves the anchor, so a change of Start cannot go together with a change of Anchor or Gap.
- {next} and {prev} move between the fields, {save} checks the form and asks with the old and the new value, {back} discards the changes and returns to the tab line. With unsaved changes it asks first. {yes} confirms, {no} cancels.
- {new} opens Own window of the chosen instance with the same fields. It asks first when the host window form holds unsaved changes.
- {delete} asks to let the instance follow the host window again.
- {instance} chooses the instance for the own window where several services exist.
- {reload} reads the windows again.

While a window is open, the header shows the mark Maintenance active (Maintenance when narrow). A closed window shows no mark.

A stack whose registry limits requests or cannot be reached is asked again in the open window, after the others, with a wait that grows up to 15 minutes.

Only changed values are sent. A form without a change is refused.
An instance without an own window is only told so on {delete}.

Details: `qhost help maintenance-window`, `man qhost-window`.
