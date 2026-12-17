---
title: Control stations
order: 13
keywords: [control station, control stations, SSH, invite, pair, token, remove, access, fingerprint]
screens: [host/stations]
---
# Control stations

A control station is another machine that asks this host questions over SSH. With the role read it only looks. With the role propose it may also propose changes, which show up as proposals from the control station and which only an admin on this host can approve. It cannot change anything itself and cannot open a shell. The list shows each station with its id, its role, the fingerprint of its key, whether it keeps the backup keys of this host and the time of its latest request, or never when the log holds none. The key itself is never shown.

- {up} and {down} mark a station, {search} filters the list. {back} clears the filter.
- {delete} asks to remove the marked station. The question shows the exact commands. {yes} runs them with sudo and {no} drops the change.
- {new} invites a station: it makes a token for the other machine. {pair} pairs this host with another one by a token. Both are explained on the page Pairing. {rekeystation} replaces the key of this host as a control station on every coupled host without pairing again, also explained there.
- {reload} reads the list again.

Removing deletes the line of the station from the key file of its account, qhost-control for the role read or qhost-control-propose for the role propose. Its key is not accepted any more and a session that is open ends. The Changes tab lists the change and takes it back.

Details: `qhost help host-tui`, `qhost control --help`.
