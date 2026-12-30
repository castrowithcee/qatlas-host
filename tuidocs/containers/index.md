---
title: Containers
order: 7
keywords: [containers, docker, start, stop, restart, engine, foreign project]
screens: [deployment/containers]
---
# Containers

The list shows every container of the host, grouped as own stack, foreign project or single containers, with name, state, image, uptime and restarts. It reads the container engine again every few seconds.

The restarts are those the container engine made itself. The column "by Qatlas Host, 7 d" counts how often Qatlas Host restarted the container in the last 7 days because it or its stack had failed. A number that keeps growing means that the container fails again and again: look at its log.

- {enter} opens the detail of the marked container, or folds the marked group.
- {left} and {right} fold and unfold groups, {search} filters the list.
- {containerlogs} opens the log of the marked container.
- {stackstart}, {stackstop} and {stackrestart} start, stop or restart the marked container after a question, where cancel is the default answer. Without root the question shows the command that runs through sudo.
- {new} takes over the foreign project of the marked row, see the page on adopting a project.
- {adoptmulti} moves several foreign projects into one source, chosen in a table, see the page on adopting several projects.
- {stackdetail} opens the detail of the own stack of the marked container or group.
- {reload} reads the list now, {menu} and a name go to another area.

A group marked as a conflict has the name of a stack but another folder.
An engine without a deploy service is read-only: no key acts on its containers, and without root it is not listed.
If the engine cannot be read, the screen says why and keeps the last list.

Details: `qhost help containers`, `man qhost-container`.
