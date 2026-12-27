---
title: Quit and copy
order: 12
keywords: [quit, exit, ctrl+c, unsaved, running, copy, clipboard, selection]
screens: [title:title.quit]
---
# Quit and copy

{quit} and {forcequit} end the interface at once. Only when quitting would lose something does a question come first. In a text field only {forcequit} quits, since {quit} types a letter there.

- The question names what would be lost: a form with unsaved changes, also a page form whose focus is on the tab line, stacks of an action or a commit still to start one after another, or a command as root or a change started here that is still under way.
- {yes} quits anyway, {no} and {enter} stay. {forcequit} in the question quits at once.
- Drag the mouse over text to copy it: the interface hands the selection to the terminal for the clipboard. {forcequit} does not copy, it quits.

An action the deploy service carries out goes on after the end. A line on the terminal then names it and the command to follow it, such as `qhost stack runs` with the stack. Further lines name the stacks that did not start and a command as root or a change that may have broken off. A change of the host that broke off stays pending in `sudo qhost host journal`.
With the mouse on, hold Shift to select text with the terminal itself. With the mouse off in Settings > General, the terminal selects text as usual.
