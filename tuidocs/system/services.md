---
title: Services
order: 14
keywords: [services, systemd, start, stop, restart, boot, log, journal, sudo]
screens: [host/services]
---
# Services

A service is a program the host keeps running in the background, such as the web server or SSH. The list shows every service of the host with its state and whether it starts at boot. Failed services come first, then running ones, then stopped ones, each by name.

- {up} and {down} mark a service, {search} filters the list. {back} clears the filter.
- {enter} opens the service: its description, since when it is in its state and the last lines of its log.
- {servicestart}, {servicestop} and {servicerestart} start, stop and restart the marked service. {serviceenable} and {servicedisable} turn on and off that it starts at boot. Only the keys that make sense for the service are shown.
- {reload} reads the list, and the open service, again.

Every change asks first. The question shows the exact command, and {yes} runs it with sudo: the interface runs `sudo qhost host apply`, which runs `systemctl` and writes the change to the journal, so the Changes page can undo it. A restart cannot be undone.
For SSH and Docker the question also names what follows, such as being cut off from the host or all containers stopping.

The log comes from the journal. Without root or the group adm or systemd-journal, the interface asks to read it with `sudo qhost host service`. If you say no, the log stays unread and the page says so.

The services of Qatlas Host itself are listed and marked as managed by Qatlas Host. They have no actions here, because Qatlas Host manages them through `qhost doctor` and `qhost update`.

Details: `qhost help host-admin`, `qhost host services --help`.
