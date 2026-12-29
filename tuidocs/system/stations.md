---
title: Control stations
order: 13
keywords: [control station, control stations, SSH, invite, pair, token, remove, access, fingerprint]
screens: [host/stations, "title:title.stationaccess"]
---
# Control stations

A control station is another machine that asks this host questions over SSH. With the role read it only looks. With the role propose it may also propose changes, which show up as proposals from the control station and which only an admin on this host can approve. A station of either role also sees the stacks of this host: for each its name, engine, state, the versions of its images with the update an update rule offers, and the result and time of its last run, never a path, address, log or error text. With the role propose it may propose a restart, an update or a deploy of a stack. These too appear as proposals from the control station, in Overview > Proposals and Deployment > Proposals, and nothing happens before you approve one. It cannot change anything itself and cannot open a shell. The list shows each station with its id, its role, the fingerprint of its key, whether it keeps the backup keys of this host and the time of its latest request, or never when the log holds none. The key itself is never shown.

- {up} and {down} mark a station, {search} filters the list. {back} clears the filter.
- {delete} asks to remove the marked station. The question shows the exact commands. {yes} runs them with sudo and {no} drops the change.
- {enter} opens Permissions of the marked station: what it may run without an approval, explained on the page Permissions.
- {new} invites a station: it makes a token for the other machine. {pair} pairs this host with another one by a token. Both are explained on the page Pairing. {rekeystation} replaces the key of this host as a control station on every coupled host without pairing again, also explained there.
- {stationaccess} appears only when this host has a rootless instance of a user who is no administrator. Such an instance answers control stations about its stacks only after you switch it on, because it does not belong to the administrators of the host. The page then lists each such instance, with yes when it answers. {stationaccess} asks to switch one, after the exact command `sudo qhost control stacks-access` with `--engine rootless:<user>`. Until it is on, no control station learns that the instance exists. The deploy service of the system engine and the instances of administrators always answer.
- {reload} reads the list again.

Removing deletes the line of the station from the key file of its account, `qhost-control` for the role read or `qhost-control-propose` for the role propose. These files are the `authorized_keys` below `/var/lib/qhost-control/.ssh/` and `/var/lib/qhost-control-propose/.ssh/`, which only root can write. Its key is not accepted any more and a session that is open ends. The Changes page lists the change and takes it back.

Details: `qhost help host-tui`, `qhost control --help`.
