---
title: General
order: 1
keywords: [general, new versions, update check, usage line, footer, theme, language, mouse, icons, editor, navigation, free proposals, usage history, container metrics, display name, host name, retention, sudo, password]
screens: ["platform/general", "title:title.freeswitch", "title:title.history", "title:title.metrics", "title:title.displayname"]
---
# General

This tab is one form with the preferences of this interface: the theme, the language, the start view, the navigation, the icons, the mouse, the usage line, the footer, the editor and the check for updates. These fields are the same in every Qatlas tool. Below them stand the fields only Qatlas Host has, such as Forget sudo after. Free proposals and Usage history appear too once the host service has answered, and Keep container metrics once a deploy service has. Display name belongs to the host, not to this device, and follows them.

- {next} and {prev} move between the fields.
- {enter} opens the list of a field with choices, where {up} and {down} mark a value and {enter} takes it. Text fields take typing.
- {save} stores the values. They apply at once, except the start view, which applies from the next start.
- {back} discards the changes and returns to the tab line. With unsaved changes it asks first, and {yes} drops them.

With the mouse on, hold Shift to select text as the terminal does.

Usage line shows or hides the line under the header with CPU, RAM, swap, the fullest disk, GPU and network, measured every two seconds, and measures nothing while it is off. Values from 80 % on are marked as a warning, from 95 % on as a failure. Footer sets how many lines the text at the bottom of the screen may take, such as the position in a long view: up to two (the default) or one. The actions of a page are not there but in the bar at the top, and the action overview lists those that do not fit. Check for updates (on by default) lets the interface ask GitHub for a newer stable release at start and then at most once a day, and shows it in the header; `QHOST_NO_UPDATE_CHECK=1` turns the check off whatever the form says.

Forget sudo after (5 minutes by default) is the time without a key or mouse input after which Qatlas Host runs `sudo -k`, and it runs it when Qatlas Host ends too, also on a termination signal. `sudo` remembers the password for a while, for every command in this terminal. Forgetting it means the next action as root asks for the password again, as usual, and nothing new shows on screen. Other terminals keep what they remember. If Qatlas Host itself runs as root (`sudo qhost`), there is nothing to forget and the setting does not apply. It is stored as `sudo_forget_minutes` in `~/.qatlas/qhost/tui.yaml`, and an older version of Qatlas Host ignores that key.

If this device has no place for the preferences, the form says so and stores nothing.
Free proposals lets agents propose commands that Qatlas Host does not check and cannot undo. Saving a changed value asks and runs with sudo: {yes} switches it, {no} leaves it as it was.
Usage history turns the record of the host load on or off and sets how long raw values, minutes and hours are kept, each coarser level at least as long as the finer one. Saving a change asks and runs with sudo, after Free proposals if both changed.
Keep container metrics sets how long a deploy service keeps the hourly values of its containers: CPU, memory and processes, with the lowest, mean, highest and 95th percentile of each hour. Allowed are 7d to 1825d, such as 90d (the default); the values of single minutes always stay 48 hours. A shorter time deletes the surplus data at once and cannot be undone. With several deploy services the form has one field each, named by its Docker engine (`system`, `rootless:<user>`). A service that is not set up, cannot be reached or is too old for this setting has no field. If its settings file cannot be used, the field only shows the message. Saving a change asks and runs with sudo, one question per changed service, after the ones above.

Display name is a short name for people, such as Shop production, at most 64 characters without control characters, empty by default. Messages of the host and of every deploy service show it next to the host name, which never changes, the Overview shows it, and a control station that asks this host lists the host under it. Saving a changed value asks and runs `sudo qhost host display-name set` or `clear`, after the ones above; a service follows at once. Without sudo the form shows the value and the question asks for it. If the file cannot be used, the field only shows the message.

Details: `qhost help notifications`, `qhost host display-name --help`, `qhost help proposals`, `man qhost-proposal-commands`, `man qhost-host-usage-history-settings`, `qhost container metrics-settings --help`.
