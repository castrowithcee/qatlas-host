---
title: Alerts
order: 2
keywords: [alerts, resource alerts, disk space, inodes, memory, swap, CPU load, forecast, threshold, warning, critical, hold time, notification, sudo]
screens: [monitoring/resources]
---
# Alerts

The host service measures disk space, inodes, memory with swap and CPU load every 10 seconds and warns before something runs out. This page shows the thresholds and changes them. It reads them from the host service without root, and a change runs `sudo qhost host resource-alert-settings set`: a question shows the command, and sudo asks for your password on the terminal. The host service follows at once.

What happens in the background:

- Each row has a warning and a critical threshold and a hold time. A level applies once the value stayed at or above its threshold for the whole hold time, and it ends once the value stayed below it for as long. A short peak therefore raises nothing, and a value that hovers at a threshold does not flap.
- Critical goes at once to every channel of the host (event resource-critical). A warning goes through the collection of the channels (resource-warning) and may wait a few minutes. When a situation ends, resource-resolved tells so and removes a message that was still waiting. A restart of the host service does not send a standing situation again. Channels and events are set on Platform > Host channels.
- The Overview names the situations that stand now, with the level, the subject, the value against its threshold and since when.

The defaults are 85 percent warning and 95 percent critical for disk space and inodes, held for 5 minutes, 90 and 95 percent for memory with swap, held for 10 minutes, and 1.5 and 2 times the number of cores for the CPU load, held for 15 minutes. Thresholds in percent go up to 100, the warning stays below the critical one, and a hold time is 0 seconds to 24 hours, written as a duration such as 10m or 1h30m.

Disk space and inodes are measured for each file system on its own. The load is the load of the last minute divided by the number of cores: 1 means every core is busy.

The disk forecast reads the hourly history of each file system (Platform > General keeps it), estimates from the trend of the last two weeks in how many days the disk is full, and warns when that is fewer days than the horizon, 7 by default and 1 to 90. Short peaks do not move the trend. It needs at least two days of history and rests while the history is off.

- {up} and {down} mark a row, {enter} or {edit} changes it.
- {reload} reads the settings again.

If the settings file of the host service cannot be used, the page names it. Until it is fixed or removed, the watch does not run.

Details: `qhost host resource-alert-settings --help`.
