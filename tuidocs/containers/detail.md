---
title: Container details
order: 1
keywords: [detail, health check, ports, mounts, networks, labels, compose files, env files]
screens: [deployment/containers/detail]
---
# Container details

The detail shows one container: its group, state, image, uptime, restarts by the container engine and restarts by Qatlas Host after a failure in the last 7 days, then the sections Health check, Ports, Mounts, Networks, Labels and Environment variables. For a container of an own stack the panel Resource use comes after Health check. The screen reads again every few seconds.

- {up}, {down}, {pageup} and {pagedown} scroll the page.
- {containerlogs} opens the log of this container.
- {stackstart}, {stackstop} and {stackrestart} start, stop or restart it, after a question as in the list. The detail shows the new state afterwards.
- {new} takes over the foreign project of this container, see the page on adopting a project.
- {statsperiod} changes the period of the Resource use panel: 24 hours, 7 days (the first choice), 30 days or 90 days. It shows the peak, the value that stayed below in 95 of 100 readings ("usually at most"), the limit or "no limit" and the share of the limit that the peak used, with a warning from 80%.
- {stackdetail} opens the detail of the own stack of this container.
- {reload} reads the detail now.
- {back} returns to the list.

The command and the output of the health check are shown as the container produced them and can hold secrets.
A container of a foreign project also shows its folder and the sections Compose files and Env files, as the project's labels name them.

Details: `qhost help containers`, `man qhost-container-show`, `man qhost-container-stats`.
