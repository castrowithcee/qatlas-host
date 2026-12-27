---
title: Logs
order: 2
keywords: [logs, journal, system log, journalctl, errors, warnings, failed service, out of memory, disk full, crash, filter, sudo]
screens: [monitoring/logs]
---
# Logs

The system log (the journal) holds the messages of the host and its services. Only root may read all of it, so the page reads nothing on its own: {reload} runs `sudo qhost logs`, and sudo asks for your password on the terminal. Qatlas Host reads the journal with `journalctl`, at most the newest 5000 entries, and never through its host service. Started as root, the interface reads at once.

The interface makes sudo forget the password after the idle time set in Settings > General. The page then drops what it read and shows nothing of the journal until {reload} reads again.

The summary shows the errors and warnings of the last 24 hours, one row per service: how many, when last, and what it means. Below the list the marked service shows its first and last time, an example message and the explanation of each known pattern, such as memory that ran out, a full disk, a disk with errors, a service that failed or a program that crashed.

- {up} and {down} mark a service, {search} filters the list.
- {enter} shows all entries of the marked service.
- {filter} opens the filter of the full view: service, severity, period and text.

The full view lists the entries newest first, 100 per page, with the whole message of the marked entry below. The lines above the list name the filter and the exact command it was read with.

- {logsnext} reads the next page of older entries, {logsprev} the page before.
- {back} leads back to the summary.

When more entries exist than were read, the page says so: the counts are then a lower bound, and a shorter period shows all of them.

Details: `qhost logs --help`.
