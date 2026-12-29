---
title: Storage
order: 7
keywords: [storage, stored data, size, oldest entry, retention, clean up, disk space]
screens: ["platform/storage", "title:title.storageentry", "title:title.storageclean"]
---
# Storage

This section of the settings lists every store of the host service and of each deploy service, grouped by service: its name, its size, its oldest entry and its retention, which is how long it keeps its data. A store with the retention none keeps everything it has. No raw data is shown.

- {enter} or a click on the marked row shows every value of that store, one per line. A retention that is a rule of its own, such as the rules of each stack, is written out there.
- {storageclean} or the button above the list asks, then deletes in every store what is older than its retention and hands the space back. {yes} confirms, {no} cancels. It needs root, so a further question with the command follows when you are not root. A result lists what each store gave back.
- {reload} reads the stores again.
- {up} and {down} move through the list, and {enter} on the row of a service folds its stores. {left} leads back to the sections.
- {search} searches the whole window of the settings, not this list.

A service that cannot be read, such as one that is not running, is named above the list and the others are still shown.
Only expired data goes. A file that is too large to compact for lack of free space is still cleaned and marked as not compacted. Backups of a stack keep following the rules of their stack.

Details: `qhost help stored-data`, `man qhost-storage`.
