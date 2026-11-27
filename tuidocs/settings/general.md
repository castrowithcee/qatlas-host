---
title: General
order: 1
keywords: [general, theme, language, mouse, icons, editor, navigation, free proposals, usage history, retention]
screens: ["settings/general", "title:title.freeswitch", "title:title.history"]
---
# General

The General tab is one form with the preferences of this interface: Theme, Start area, Language, Mouse, Icons, Navigation and Editor. Free proposals and the usage history appear too once the host service has answered.

- {next} and {prev} move between the fields.
- {left} and {right} choose a value in a field with choices. Text fields take typing.
- {save} stores the values. They apply at once, except the start area, which applies from the next start. If this device has no place for the preferences, the form says so and stores nothing.
- {back} discards the changes and returns to the tab line. With unsaved changes it asks first, and {yes} drops them.

Free proposals decides whether agents may propose commands that qhost does not check and cannot undo. Nothing runs before an administrator runs a proposal. Saving a changed value asks about it and runs with sudo: {yes} switches it, {no} leaves it as it was.

Usage history turns the history of the host load on or off and sets how long raw values, minutes and hours are kept. Each coarser level is kept at least as long as the finer one. Turned off, the host service stops measuring at once, and existing data stays until it is older than its retention. A shorter retention deletes the surplus within the hour. Saving a changed value asks about it and runs with sudo: {yes} applies it, {no} leaves it as it was. If the host service refuses a value, its message is shown. When Free proposals changes in the same save, it is asked first.
