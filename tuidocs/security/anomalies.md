---
title: Unusual activity
order: 13
keywords: [unusual activity, anomalies, break-in, suspicion, clear, finding, service, cron, root account, preload, program files, compare, login, new place, origin, known, root, failed logins, administrator, ssh key, port, sudo]
screens: ["security/anomalies", "title:title.known", "title:title.anoclear", "title:title.anoaccept", "title:title.anocheck"]
---
# Unusual activity

What the security watch of the host found, in three blocks from top to bottom. Every finding is also sent to your notification channels. The first look on a host only learns what is normal and reports nothing.

1. **Break-in suspected**: someone logged in after many failed tries or after a ban of their address. It stays until an administrator clears it with a reason.
2. **Open findings**: a service, timer or cron job that neither a package nor Qatlas Host set up, a new account with the rights of root, a new preloaded library, and program files that no longer match their package. A finding stays until you mark it as known, also when the thing itself is gone ("no longer there", "differs no longer").
3. **History**: logins from a new place, many failed logins, logins as root, new administrators, new SSH keys and newly opened ports, newest first.

Each row shows the time, what happened, the account (for a finding, who it runs as), the address, file or package, and for logins whether the place is known. A place is the address a login came from. The list cuts long lines; the marked row is shown in full below it.

Below that the page says when the program files were compared last and how it ended. The comparison runs once a day. It warns when the result is too old, missing or cannot be read. It finds the usual changes, not every attack: whoever is root on this host can also change the checksums of the packages, so that the comparison sees nothing.

The page reads when it opens, without root: an administrator in the group `qhost` may read the list. If the host service is not running, the page says so, and `qhost doctor` finds the cause.

Every change asks first, shows the exact command, and {yes} runs it with sudo. sudo asks for your password on the terminal itself, the interface never sees it.

- {anoclear} clears the marked suspicion. It asks for a reason first; clear it only when you know the login was harmless.
- {known} marks the marked finding as known, or the place of the marked login, so that a later login from there is no longer reported as new.
- {programcheck} starts the comparison of the program files now. It runs in the background; the page says whether it was started, waits its turn or runs already.
- {search} filters the rows.
- {reload} reads the list again.

Details: `qhost host security --help`, `qhost help notifications`.
