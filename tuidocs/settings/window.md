---
title: Maintenance window
order: 3
keywords: [maintenance window, host window, own window, instance]
screens: ["deployment/window", "title:title.window.own", "title:title.window.ownset", "title:title.window.reset"]
---
# Maintenance window

This page shows, for every deploy service, the window that applies to it and whether it is the host window or an own window, with the next opening, the last work and a warning. A service whose window cannot be read says why.

The host window follows the place Deployment of the schedule and is changed in Settings > Schedule. This page sets an own window for one instance and lets it follow the host window again.

- {new} opens Own window of the chosen instance, with Days (daily or weekdays such as mon,thu), Start (HH:MM), Duration (1m to 12h) and Time zone (local or an IANA name). {save} asks with the old and the new value, {back} discards the changes.
- {delete} asks to let the instance follow the host window again.
- {instance} chooses the instance where several services exist.
- {reload} reads the windows again.

While a window is open, the states show the mark Maintenance active (Maintenance when narrow). A closed window shows no mark.

A stack whose registry limits requests or cannot be reached is asked again in the open window, after the others, with a wait that grows up to 15 minutes.

Only changed values are sent. A form without a change is refused.
An instance without an own window is only told so on {delete}.

Details: `qhost help maintenance-window`, `man qhost-window`.
