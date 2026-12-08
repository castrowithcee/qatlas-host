---
title: Overview
order: 2
keywords: [overview, areas, host, monitoring, deployment, load, cpu, memory, swap, disk, usage, cards, services, attention, runs]
screens: [overview]
---
# Overview

The first area and the start screen of the interface. It shows how the host is doing and starts nothing itself: every card and line only leads to where it belongs.

The screen has one section per area that has something to show, each under the title of the area, in the order of the areas: Host, Monitoring and, while it is switched on, Deployment. Deployment has no section while it is switched off. An area that gains something to show joins the screen in its place. From top to bottom:

- **Host** shows whether the host service answers (reachable, unreachable) and how many proposals of the host service are open. A change that waits for your confirmation comes first. What needs attention on the host follows as its own group, **Attention**: a restart that the host waits for, the system services in the failed state with the time since which they failed, and the processes the kernel ended in the last 24 hours because the memory was full, with program, service and time. A failed service stays listed until it runs again, a kill until the 24 hours are over.
- **Monitoring** shows the load of the host and leads nowhere while the area has no page. **Usage** shows CPU, load average, memory, swap and each file system as a number with a live line. While the area is shown the values arrive live, every few seconds, over one open connection to the host service, and the connection is closed when you leave the area. An older host service without that connection, or one whose live connections are all in use, is read once per refresh instead, and the screen says so. A value the host does not provide, such as swap on a host without it, stays empty. Beside each number a one-line braille line shows the latest measurements, one point per measurement, so it fills from left to right after the area opens and then moves on with every new value. The height carries the meaning, so it reads without colour; the number turns to a warning and then to a failure colour as the value rises. Percentages run from 0 to 100 %, the load from 0 to the number of cores, memory, swap and file systems from 0 to their size. With less room the line shows the latest measurements, and on a small terminal it disappears and leaves the label and the number. If the host service cannot be reached the section says so and keeps the last values.
- **Deployment** counts and lists what the deploy service runs: cards, services, attention and recent runs, as described below.

The groups of the sections:

- **Waiting for your confirmation** is part of Host and appears only while a change that was made with a deadline (`host apply --revert-after`) has not been confirmed. Each line shows when the change was made and how long is left. If nobody confirms, the host takes the change back by itself at the deadline: a timer started for that purpose does it as root, even after a restart. {enter} on the line asks to keep the change and then hands the terminal to `sudo qhost host confirm`. Confirming works only from a new SSH login that began after the change, not from tmux, screen, the console or the session that made the change; from there the command is refused and nothing changes. A change past its deadline reads "being taken back now" and cannot be confirmed any more. When the interface starts it names such a change in a notice. The interface reads the deadline from the timer files of these orders, which every user may read, so it needs no rights of its own.
- **Cards** of Deployment count the stacks that are running, stopped, paused and with findings or warnings, the stacks with an update available, the containers that are unhealthy or restarting, and the open proposals of the deploy service. A stack with an error or a warning is counted once, and in its state as well. A dash means the number could not be read.
- **Services** of Deployment tell whether each deploy service answers: reachable, unreachable or, for a deploy service that does not exist yet, missing.
- **Attention** of Deployment lists the stacks that need a look, each with its reason in one word: failed last run, paused after a rollback, missing data folders, an unreadable stack, a failed container, a halted repair or findings. Below them, marked with the warning sign, come the stacks that only carry a warning: check warnings, uncommitted changes or a last run that did not become ready. A missing or silent deploy service is listed here too, and the other parts show what can still be read.
- **Recent runs** of Deployment list the newest runs with stack, start and result, running ones first.

A small terminal gives up groups in a fixed order, whichever section they belong to: first the recent runs, then the services, then the cards and the host lines. The load, a change that waits for confirmation and attention stay the longest, and a section whose groups are all given up loses its title too.

- {enter} on a card or line opens the page of its area. On a stack or a run it opens the stack detail. {back} leads from there to the overview again, on the same line, and in an area that you opened from a card at the point where it would lead to the tab line. Changing the area in any other way forgets where you came from.
- {up}, {down}, {left}, {right}, {first} and {last} move the selection, which is marked with ">" and a frame. {up} on the first line leads to the tab line, and {down} or {enter} from the tab line to the content. A click selects a card or line, and a click on the selected one opens it.
- {reload} reads the service again, {menu} switches the area.
