---
title: Overview
order: 2
keywords: [overview, load, cpu, memory, swap, disk, usage, cards, services, attention, runs]
screens: [overview]
---
# Overview

The first area and the start screen of the interface. It shows how the host is doing and starts nothing itself: every card and line only leads to where it belongs.

From top to bottom:

- **Usage** shows CPU, load average, memory, swap and each file system as a bar with its number. While the area is shown the values arrive live, every few seconds, over one open connection to the host service, and the connection is closed when you leave the area. An older host service without that connection, or one whose live connections are all in use, is read once per refresh instead, and the screen says so. A value the host does not provide, such as swap on a host without it, stays empty. Beside each bar a one-line history of the last hour runs, one point per minute and up to 60 of them, drawn in eight heights: the height carries the meaning, so it reads without colour. Percentages run from 0 to 100 %, the load from 0 to the number of cores, memory, swap and file systems from 0 to their size. A minute without a value stays blank. The line fills when the area opens, from the history the host service keeps, and then continues with the live values as one mean per minute. The history is asked for once each time the area becomes visible, never again while it stays. With less room than 60 cells the line shows the latest minutes, and on a small terminal it disappears before the bar does. Where the history is off or cannot be read, the dimmed words "No history" take the place of the line and it builds up from the live values alone. If the host service cannot be reached the section says so and keeps the last values.
- **Cards** count the stacks that are running, stopped, paused and with findings or warnings, the stacks with an update available, the containers that are unhealthy or restarting, and the open proposals of both services. A stack with an error or a warning is counted once, and in its state as well. A dash means the number could not be read.
- **Services** tell whether the host service and each deploy service answer: reachable, unreachable or, for a deploy service that does not exist yet, missing.
- **Attention** lists the stacks that need a look, each with its reason in one word: failed last run, paused after a rollback, missing data folders, an unreadable stack, a failed container, a halted repair or findings. Below them, marked with the warning sign, come the stacks that only carry a warning: check warnings, uncommitted changes or a last run that did not become ready. A missing or silent deploy service is listed here too, and the other parts show what can still be read.
- **Recent runs** list the newest runs with stack, start and result, running ones first.

A small terminal gives up parts in a fixed order: first the recent runs, then the services, then the cards. Usage and attention stay the longest.

- {enter} on a card opens its area. On a stack or a run it opens the stack detail. {back} leads from there to the overview again, on the same line, and in an area that you opened from a card at the point where it would lead to the tab line. Changing the area in any other way forgets where you came from.
- {up}, {down}, {left}, {right}, {first} and {last} move the selection, which is marked with ">" and a frame. {up} on the first line leads to the tab line, and {down} or {enter} from the tab line to the content. A click selects a card or line, and a click on the selected one opens it.
- {reload} reads the service again, {area} switches the area.
