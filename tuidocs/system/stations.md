---
title: Control stations
order: 13
keywords: [control station, control stations, SSH, remove, access, fingerprint]
screens: [system/stations]
---
# Control stations

A control station is another machine that may ask this host read-only questions over SSH. It cannot change anything and cannot open a shell. The list shows each station with its id, its role, the fingerprint of its key and the time of its latest request, or never when the log holds none. The key itself is never shown.

- {up} and {down} mark a station, {search} filters the list. {back} clears the filter.
- {delete} asks to remove the marked station. The question shows the exact commands. {yes} runs them with sudo and {no} drops the change.
- {reload} reads the list again.

Removing deletes the line of the station from the key file of the account qhost-control. Its key is not accepted any more and a session that is open ends. The Changes tab lists the change and takes it back.
Pairing a station is not built yet: for now its line goes into that key file by hand, which only root can do.

Details: `qhost help host-tui`, `qhost control --help`.
