---
title: Container and service log
order: 2
keywords: [log, output, container, service, level, diagnose, follow, period, save]
screens: [deployment/containers/clog, detail/clog, deployment/runs/clog]
---
# Container and service log

This view shows lines that arrive over time: the output of one container in Containers, the merged output of all containers of a stack in the stack detail, and in Runs the log of the deploy service with the level of each entry.

- {up}, {down}, {pageup}, {pagedown}, {first} and {last} scroll.
- {log.follow} follows the newest line. {log.filter} chooses the period.
- {search} searches the lines, {log.next} and {log.prev} jump between matches.
- {log.wrap} wraps long lines, {log.time} shows the time column.
- {savelog} saves the lines the view holds as a new file. {reload} reads again. {back} closes the log.
- Deploy service: {loglevel} cycles the lowest level shown (all, info, warn, error).
- Deploy service: {diagnose} collects a diagnostic package and saves it as a file.

The package holds the host name and paths, so check it before you pass it on. A second press while it runs only says so.
