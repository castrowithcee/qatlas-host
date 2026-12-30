---
title: General
order: 1
keywords: [general, appearance, new versions, update check, usage line, status bar, footer, theme, language, mouse, right click, context menu, tooltips, icons, pictures, editor, sudo, password]
screens: ["platform/general"]
---
# General

The sections Appearance (theme, icons, pictures, usage line, status, footer) and General (language, start view, mouse, right click, tooltips, editor, check for updates, Forget sudo after) hold the preferences of this device. Except Forget sudo after, these fields are the same in every Qatlas tool. What applies to the whole host is in Settings > Host.

- {next} and {prev} move between the fields.
- {enter} opens the list of a field with choices, where {up} and {down} mark a value and {enter} takes it. Text fields take typing.
- A choice applies and is stored at once, and a text once {enter} takes it or the field is left, so there is nothing to save. The start view applies from the next start.
- {back} closes the settings without a question.

With the mouse on, hold Shift to select text as the terminal does. Right click lets the right button open the context menu of an entry; switched off, a click with Alt and a long press still open it. With the mouse off none of them does. Tooltips (on by default) shows beside the resting pointer what a click would do and its key, and on a value of the usage line a card with all values; switched off, the highlight under the pointer stays. It is stored as `tooltips` in `~/.qatlas/qhost/tui.yaml`, and an older version of Qatlas Host ignores that key.

Where the terminal draws pictures, the icons before the main points and the actions are pictures and need no special font; Pictures (automatic by default) set to off keeps characters. Icons chooses those characters: Unicode (the default) draws plain symbols, Nerd Font needs a matching patched font in the terminal, none shows no icon at all, no picture either. Usage line shows or hides the line with CPU, RAM, swap, the fullest disk, GPU and network, measured every two seconds, and measures nothing while it is off. Values from 80 % on are marked as a warning, from 95 % on as a failure. Status (at the bottom by default) decides where the states, the messages, the usage line and the note on a release stand: in a status bar in the last line, or at the top in the header, with the usage line under it. Footer sets how many lines the text at the bottom of the screen may take while the status is at the top: up to two (the default) or one. The actions of a page are not there but in the bar at the top, and the action overview lists those that do not fit. Check for updates (on by default) lets the interface ask GitHub for a newer stable release at start and then at most once a day, and shows it among the states; `QHOST_NO_UPDATE_CHECK=1` turns the check off whatever the setting says.

Forget sudo after (5 minutes by default) is the time without a key or mouse input after which Qatlas Host runs `sudo -k`, and it runs it when Qatlas Host ends too, also on a termination signal. `sudo` remembers the password for a while, for every command in this terminal. Forgetting it means the next action as root asks for the password again, as usual, and nothing new shows on screen. Other terminals keep what they remember. If Qatlas Host itself runs as root (`sudo qhost`), there is nothing to forget and the setting does not apply. It is stored as `sudo_forget_minutes` in `~/.qatlas/qhost/tui.yaml`, and an older version of Qatlas Host ignores that key.

If a value cannot be stored, for instance because this device has no place for the preferences, the reason stands under the field and the earlier value stays in force.
