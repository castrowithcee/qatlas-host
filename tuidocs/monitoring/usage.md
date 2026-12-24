---
title: Usage
order: 1
keywords: [usage, load, CPU, memory, swap, disk, GPU, network, chart, history, live]
screens: [monitoring/usage]
---
# Usage

The load of the host in large charts, one value at a time: CPU, load, memory, swap, each file system, GPU and network. A click on a value in the usage line at the top opens this page with that value.

- {left} and {right} show the value before or after. A click on its name does the same.
- {statsperiod} changes the period: live, 1 hour, 24 hours or 7 days.
- {up} and {down} scroll when the charts do not fit, as with many file systems.

Live values come with the tick of the usage line. The page keeps the last 20 minutes of them while the interface runs.

The host service stores CPU, load, memory, swap and file systems, set under Platform > General. GPU and network show only live. Without that history the page shows the live values and {enter} leads to the setting.

The load is only measured by the host service. Without it the page shows no live load.

Details: `qhost host usage-history --help`.
