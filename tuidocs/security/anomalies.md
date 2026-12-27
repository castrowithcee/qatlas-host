---
title: Unusual activity
order: 13
keywords: [unusual activity, anomalies, login, new place, origin, known, root, failed logins, administrator, ssh key, port, sudo]
screens: ["security/anomalies", "title:title.known"]
---
# Unusual activity

What the security watch of the host found, newest first. Every minute Qatlas Host looks for a login from a place it has not seen before, many failed logins from one address, a login as root, a new administrator, a new SSH key and a newly opened port. Each finding is listed here and sent to your notification channels. The first look on a host only learns what is normal and reports nothing.

Each row shows the time, what happened in plain words, the account, the address or detail (the fingerprint of a new key, the port that opened) and whether the place is known. A place is the address a login came from.

The page reads when it opens, without root: an administrator in the group `qhost` may read the list. If the host service is not running, the page says so, and `qhost doctor` finds the cause.

- {known} marks the place of the marked row as known, so a later login from there is no longer reported as new. It asks first and shows the exact command, `sudo qhost host security known <address> --output json`, and {yes} runs it with sudo. sudo asks for your password on the terminal itself, the interface never sees it. The command only adds the address to the list of known places.
- {search} filters the rows.
- {reload} reads the list again.

Details: `qhost host security --help`, `qhost help notifications`.
