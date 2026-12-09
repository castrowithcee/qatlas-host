---
title: Change an alert
order: 3
keywords: [alerts, change, threshold, warning, critical, hold time, forecast, horizon, sudo]
screens: ["title:title.resources", "title:title.resask"]
---
# Change an alert

The form changes the marked row of Alerts. Only a field you change is sent.

- Warning at and Critical at: the thresholds. Disk space, inodes and memory are percent used, above 0 and at most 100. The CPU load is a multiple of the number of cores, for example 1.5. The warning must stay below the critical one.
- Held for: how long a value must stay beyond a threshold before the level applies, and below it before the level ends, from 0s to 24h, for example `10m` or `1h30m`.
- Forecast and Warn under (days): switch the disk forecast on or off and set the horizon, 1 to 90 days.
- {save} checks that the values are numbers and durations, then asks to run `sudo qhost host resource-alert-settings set` with the changed values. The host service checks the bounds and names a value it refuses. {back} discards the form.

The question shows the command. {yes} runs it, and sudo asks for your password on the terminal. The host service follows at once, and a standing situation is judged by the new thresholds from the next measurement.
