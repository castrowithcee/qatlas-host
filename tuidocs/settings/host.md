---
title: Host
order: 2
keywords: [host, free proposals, usage history, container metrics, display name, host name, retention, sudo]
screens: ["platform/host", "title:title.freeswitch", "title:title.history", "title:title.metrics", "title:title.displayname"]
---
# Host

This section holds the settings of the whole host, not of this device: the display name, Free proposals, the usage history and the retention of the container metrics of each deploy service. A field appears once the file or the service behind it has answered. While no service can be reached, the section is missing.

- {next} and {prev} move between the fields.
- {enter} opens the list of a field with choices, where {up} and {down} mark a value and {enter} takes it. Text fields take typing.
- {save} asks one question per changed setting and runs each with sudo: {yes} changes it. After {no} or a refused sudo nothing has changed, and your input still waits to be saved.
- {back} closes the settings. With unsaved changes it asks first, and {yes} drops them.

Display name is a short name for people, such as Shop production, at most 64 characters without control characters, empty by default. Messages of the host and of every deploy service show it next to the host name, which never changes, the Overview shows it, and a control station that asks this host lists the host under it. Saving a changed value asks and runs `sudo qhost host display-name set` or `clear`, after the other questions; a service follows at once. Without sudo the section shows the value and the question asks for it. If the file cannot be used, the field only shows the message.
Free proposals lets agents propose commands that Qatlas Host does not check and cannot undo. Saving a changed value asks and runs with sudo: {yes} switches it.
Usage history turns the record of the host load on or off and sets how long raw values, minutes and hours are kept, each coarser level at least as long as the finer one. Saving a change asks and runs with sudo, after Free proposals if both changed.
Keep container metrics sets how long a deploy service keeps the hourly values of its containers: CPU, memory and processes, with the lowest, mean, highest and 95th percentile of each hour. Allowed are 7d to 1825d, such as 90d (the default); the values of single minutes always stay 48 hours. A shorter time deletes the surplus data at once and cannot be undone. With several deploy services the section has one field each, named by its Docker engine (`system`, `rootless:<user>`). A service that is not set up, cannot be reached or is too old for this setting has no field. If its settings file cannot be used, the field only shows the message. Saving a change asks and runs with sudo, one question per changed service, after the other ones.

Details: `qhost help notifications`, `qhost host display-name --help`, `qhost help proposals`, `man qhost-proposal-commands`, `man qhost-host-usage-history-settings`, `qhost container metrics-settings --help`.
