---
title: Monitoring
order: 12
keywords: [monitoring, logs, journal, system log, errors, warnings, alerts, disk, memory, load, forecast, thresholds]
screens: [monitoring]
---
# Monitoring

Monitoring watches the host. Its page Usage draws the load of the host in large charts, live and from the stored history. Its page Logs shows the system log of the host, the journal, in plain words: the errors and warnings of a period grouped by service, with explanations of known patterns, and all entries with filters. Its page Alerts sets when the host service warns that disk space, inodes, memory or CPU load run short.

- {up} and {down} move through the sidebar, {enter} shows a page, and {next} or {enter} once more leads into it.
- {reload} reads the page again.

Logs only reads. Alerts changes the settings of the host service, and only through `sudo`, after a question that shows the command.

Details: `qhost help host-tui`, `qhost logs --help`, `qhost host resource-alert-settings --help`.
