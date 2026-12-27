---
title: Assessment
order: 9
keywords: [assessment, score, findings, urgency, critical, important, accept, reason, fix, root, sudo, security]
screens: [security/assess]
---
# Assessment

Lists what needs attention on the host to keep it safe, most urgent first, and gives a score that sums it up. The score never stands alone: it is the number above the list, and what counts is the list.

The first panel shows the score (100 means nothing is open), how many findings are open as critical, important and notes, when the checks ran and whether root was there. A card above it names the checks that have no full result. Critical findings weigh most in the score, so a pile of notes cannot hide a critical one. A check that needs root and ran without it says so and adds nothing to the score. Below it the list has one group per urgency, then the accepted findings. The marked finding is explained under the list: one sentence on why it matters and, where Qatlas Host can fix it, what the fix runs.

The checks cover SSH (login with a password or as root), the firewall (on, blocking everything that is not opened), ports without a reason, container ports that Docker opens around the firewall, security updates and a needed restart, automatic updates, a tool that bans attackers, users with administrator rights and sudo without a password.

The page reads when it opens, without root. SSH settings and some more checks need root. {reload} then asks first: the question shows the exact command, `sudo qhost security assess --output json`, and {yes} runs it with sudo. sudo asks for your password on the terminal itself, the interface never sees it. The command only reads. After it the page shows the time and "with root". Where the interface runs as root, it reads with root at once.

- {reload} checks the host again.
- {showbans} opens the list of blocked addresses on Security > Firewall. It appears when a ban tool runs and the page shows the number of bans.
- {assessfix} fixes the marked finding where Qatlas Host can: the question shows the finding and why it matters and the exact `sudo qhost host apply` command, and {yes} runs it. A fix that needs a reason from you, such as why a port is open, asks for it first. Every fix can be undone on Host > Changes, except a restart.
- {assessaccept} accepts the marked finding on purpose. You write a reason, which is required. Qatlas Host saves it with the finding in `/etc/qhost/security.json` and changes nothing else on the host. The finding moves to Accepted with its reason and no longer counts for the score.
- {delete} on an accepted finding withdraws the acceptance, so it counts again. An acceptance that no finding matches any more, for example because the cause is gone, stays in the list so you can withdraw it.

The same list is printed by `qhost security assess`, as text or with `--output json`. The Overview shows how many findings are open per urgency.

Details: `qhost security assess --help`, `qhost help security-assessment`.
