---
title: Usage history
order: 20
keywords: [usage history, retention, load, settings, general, sudo]
screens: [title:title.history]
---
# Usage history

The question belongs to the Usage history fields under Settings, General. They turn the history of the host load on or off and set how long raw values, minutes and hours are kept. Each coarser level is kept at least as long as the finer one.

- Turned off, the host service stops measuring and writing at once. Existing data stays until it is older than its retention, then it is deleted.
- A shorter retention deletes the surplus within the hour.
- Yes runs the sudo command shown and the host service follows at once. If it refuses a value, its message is shown.
- {yes} does it. {no} cancels.
