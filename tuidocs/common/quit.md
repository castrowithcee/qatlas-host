---
title: Quit and copy
order: 12
keywords: [quit, exit, ctrl+c, unsaved, running, copy, clipboard, selection]
screens: [title:title.quit]
---
# Quit and copy

{quit} and {forcequit} end the interface at once. In a text field only {forcequit} quits, since {quit} types a letter there.

## The question before quitting

The interface asks first only when quitting would lose something:

- A form has changes that are not saved, also a page form whose focus is on the tab line.
- An action on several stacks has stacks still to go. The interface starts them one after another, so they would not start.
- A command run as root is still under way. Quitting can break it off.
- A change started here is still under way, possibly in several steps.

The question names what would be lost. {yes} quits anyway, {no} and {enter} stay. {forcequit} in the question quits at once.

## After the end

An action the deploy service carries out goes on without the interface. After the end, a line on the terminal names it and the command to follow it, such as qhost stack runs with the stack. Further lines name the stacks that did not start and a command as root or a change that may have broken off. A change of the host that broke off stays pending in sudo qhost host journal.

## Copy text

Drag the mouse over text to copy it: the interface hands the selection to the terminal for the clipboard. {forcequit} does not copy, it quits. With the mouse on, hold Shift to select text with the terminal itself; with the mouse off in Settings, General, the terminal selects text as usual.
