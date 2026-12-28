---
title: Unusual activity
order: 13
keywords: [unusual activity, automatic reaction, countermeasure, proposal, block address, lock account, end session, anomalies, break-in, suspicion, clear, finding, service, cron, root account, preload, program files, compare, AIDE, system files, changed files, accept, login, new place, origin, known, root, failed logins, administrator, ssh key, port, sudo]
screens: ["security/anomalies", "title:title.known", "title:title.anoclear", "title:title.anoaccept", "title:title.anocheck", "title:title.anofiles", "title:title.anoreaction"]
---
# Unusual activity

What the security watch of the host found, in three blocks from top to bottom. Every finding is also sent to your notification channels. The first look on a host only learns what is normal and reports nothing.

1. **Break-in suspected**: someone logged in after many failed tries or after a ban of their address. It stays until an administrator clears it with a reason.
2. **Open findings**: a service, timer or cron job that neither a package nor Qatlas Host set up, a new account with the rights of root, a new preloaded library, and program files that no longer match their package. A finding stays until you mark it as known, also when the thing itself is gone ("no longer there", "differs no longer").
3. **History**: logins from a new place, many failed logins, logins as root, new administrators, new SSH keys and newly opened ports, newest first.

## Changed system files

With the recipe `aide` installed, AIDE checks all system files once a day, not only programs: also settings, scripts and new or deleted files that belong to no package. What an update of packages or Qatlas Host itself changed goes into the stored state on its own, without a message. The rest is listed as one row for each folder and kind (new, changed or deleted), with the files below it. A group with many files names only the first of them; marking the group as known takes all of them. The first run only makes the stored state and reports nothing.

Marking a file or a group as known takes exactly the content that was seen into the stored state. A later change is reported again. The stored state is on this same host: whoever has the rights of root can also change it, so this finds changes by mistake and the usual attacks, not every one.

## What you can do about a suspected break-in

Under a suspicion stand the countermeasures that Qatlas Host proposes, in the order they are best applied, each with its state. No proposal runs without your confirmation; the only thing that acts by itself is the automatic reaction, and only while you switched it on (see below). There are four:

- **End the session**: cuts off that one login and every program it started, also one left running in the background such as tmux. It does not lock the account, and the person can log in again. It cannot be undone.
- **Block the address**: fail2ban or CrowdSec refuses the address for 24 hours, and it can be taken back. A login that is open from there loses its connection, but its programs may go on until you end the session. The same person can come from another address.
- **Lock the account**: nobody can log in to it any more, with a password or an SSH key. It does not end a login that is already open, and it does not stop services of the account.
- **Remove a new SSH key**: takes away a key that appeared after the suspicious login. Older keys stay, and so does a login that is already open.

What Qatlas Host does not propose is named under the marked suspicion with the reason. Without fail2ban and CrowdSec nothing can block an address; {recipeinstall} installs fail2ban.

With these proposals you cannot lock yourself out: the address your own login came from is not blocked and your own session is not ended. The account of the last administrator who can still log in is not locked, and their last keys are not removed. A new key does not count as a way in, because it may belong to the attacker. If you run this inside tmux, Qatlas Host cannot tell which login you are using, so it treats all of your sessions as your own and ends none of them. Log in again without tmux to end one of them.

## Automatic reaction

The line under the list says whether the automatic reaction is on and how long it blocks an address. It is off until an administrator switches it on; an update never switches it on. With it on, Qatlas Host answers a suspicion of a break-in after a login over SSH by itself, at once and without asking: it ends exactly that login and blocks its address for the chosen time, 1 hour at first and at most 24 hours. That needs fail2ban or CrowdSec for the block. Accounts and SSH keys stay as they are, and their proposals wait for you.

It can lock out an administrator too, for example after many mistyped passwords. Mark your own addresses as known first ({known}). Known addresses and those of the host itself are never hit, and there are at most 10 reactions in an hour, after that only messages and proposals.

What was done stands below the suspicion as a row "done by itself". A block ends by itself. To lift it earlier, undo its entry on Host > Changes; the marked row names it. A session that was ended does not come back, but the person can log in again. The event break-in-reaction tells your notification channels, and Host > Changes marks these changes as made by Qatlas Host itself.

If the page says that the setting cannot be read, Qatlas Host does not react by itself meanwhile and the switch is not offered.

- {edit} switches the reaction on or off and changes the time of the block. It asks first and runs with sudo.

- {approve} on a suspicion runs all of its open proposals after one question; on the row of one proposal it runs only that one. One that a safety rule refuses changes nothing, and the others still run.

Each row shows the time, what happened, the account (for a finding, who it runs as), the address, file or package, and for logins whether the place is known. A place is the address a login came from. The list cuts long lines; the marked row is shown in full below it.

Below that the page says when the program files were compared last and how it ended. The comparison runs once a day. It warns when the result is too old, missing or cannot be read. It finds the usual changes, not every attack: whoever is root on this host can also change the checksums of the packages, so that the comparison sees nothing.

Below it, when the recipe `aide` is installed, the page says the same about the last check of the system files.

The page reads when it opens, without root: an administrator in the group `qhost` may read the list. If the host service is not running, the page says so, and `qhost doctor` finds the cause.

Every change asks first, shows the exact command, and {yes} runs it with sudo. sudo asks for your password on the terminal itself, the interface never sees it.

- {anoclear} clears the marked suspicion. It asks for a reason first; clear it only when you know the login was harmless.
- {known} marks the marked finding, group or file as known, or the place of the marked login, so that a later login from there is no longer reported as new.
- {programcheck} starts the comparison of the program files now. It runs in the background; the page says whether it was started, waits its turn or runs already.
- {filecheck} starts the check of the system files now, when the recipe `aide` is installed. It works like {programcheck}.
- {search} filters the rows.
- {reload} reads the list again.

Details: `qhost host security --help`, `qhost help notifications`.
