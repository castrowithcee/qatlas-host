---
title: General
order: 1
keywords: [general, usage line, footer, theme, language, mouse, icons, editor, navigation, free proposals, usage history, retention]
screens: ["settings/general", "title:title.freeswitch", "title:title.history"]
---
# General

This tab is one form with the preferences of this interface: Theme, Start area, Language, Mouse, Icons, Navigation, Editor, Usage line and Footer. Free proposals and Usage history appear too once the host service has answered.

- {next} and {prev} move between the fields.
- {left} and {right} choose a value in a field with choices. Text fields take typing.
- {save} stores the values. They apply at once, except the start area, which applies from the next start.
- {back} discards the changes and returns to the tab line. With unsaved changes it asks first, and {yes} drops them.

Usage line shows or hides the line under the header with CPU, RAM, swap, the fullest disk, GPU and network, measured every two seconds, and measures nothing while it is off. Values from 80 % on are marked as a warning, from 95 % on as a failure. Footer sets one or two lines for the key hints. With two lines, hints give way later.

If this device has no place for the preferences, the form says so and stores nothing.
Free proposals lets agents propose commands that qhost does not check and cannot undo. Saving a changed value asks and runs with sudo: {yes} switches it, {no} leaves it as it was.
Usage history turns the record of the host load on or off and sets how long raw values, minutes and hours are kept, each coarser level at least as long as the finer one. Saving a change asks and runs with sudo, after Free proposals if both changed.

Details: `qhost help proposals`, `man qhost-proposal-commands`, `man qhost-host-usage-history-settings`.
