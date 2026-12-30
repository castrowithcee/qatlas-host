---
title: Control
order: 10
keywords: [control, control station, hosts, coupled, paired, reachable, unreachable, host key, fingerprint, load, alerts, backup, updates, backup keys, kept]
screens: [control, title:title.ctlshowkeys, title:title.ctlkeysshown]
---
# Control

The main point for the hosts this host is coupled to. It appears only while the purpose area control is on (`sudo qhost area on control`). The list only reads. Besides read questions, the host service sends only the new key of an open key swap (see below) and the proposals you send from the view of a host (see Proposals).

The list has one line per host: its name (the address, with the port when it is not 22), preceded by the display name the host gave itself when it has one (Settings > Host there), so a host reads as "Shop production (web.example.org)", its state, the version of Qatlas Host, the load as a share of CPU, memory and the disk `/`, and the time of the last query. Failing shows how many stacks of the host are in the state failing, or "not available" for a host of an older version that does not report its stacks. It stands out only above zero, and it is one of the columns that drop out first on a narrow terminal. Alerts shows how many processes the host ended for lack of memory in the last 24 hours, or "not available" for a host of an older version that does not answer the question. Last backup shows the date and result of the last regular backup (ok, failed or incomplete, with "too old" when it is overdue), "off" when the backup is switched off or "none yet". Open updates shows how many updates are open, how many of them are security updates and whether a restart is needed, or "unsupported" for a host without a package manager Qatlas Host knows. Both show "not available" for a host of an older version that does not answer the question. Problems show in the warning colour.

- **reachable**: the last query got an answer.
- **not checked yet**: no query has finished since the host service started.
- **waiting for admission**: the host came with the list of another control station and has not let this one in yet, see Add a device.
- **unreachable**, with the cause: no connection, host key changed, access refused, invalid answer or no answer in time.

The host service asks each host over SSH every 5 minutes, with the key of this host, and sends only fixed read questions: the version, the load, the alerts, the last backup, the open updates, the stacks and, if this station may keep them, the backup keys. The answer to the alerts holds only the time, the program and the service of each entry. The answer to the backup holds only when the last run ended and how. The answer to the updates holds only counts. The answer to the stacks holds, for each stack, its name, engine, state, the version of each image variable with the version an update within its update rule goes to, and the result and time of its last run, never a path, address, image, commit, log or error text. No error text or package name is sent. The names of the backup targets and their keys, encrypted for this station alone, are sent only if the host let this station keep the backup keys. Before it logs in, it compares the host key with the one saved when the host was paired. If the key differs, nothing is sent.

The column Key swap is empty while every host holds the current key of this station, and shows "open" for a host that still accepts only an older one, after a key replacement that could not reach it. The list then says so above it, and the view of the host repeats it in the panel Pairing. The host service moves such a host at its next contact, while the purpose area control is on, by sending only the public half of the new key over the forced command of the pairing. The next replacement of the key under Host > Control stations ({rekeystation}) moves it as well. Both sides record each swap with the id of the station, never a key.

If the key is lost or may be in other hands, replacing it does not help: whoever holds the old key could replace it too. On each host remove this control station under Host > Control stations and pair again with a new token.

- {enter} opens the view of the marked host: the state with the cause and the next step, the readings (cores, load, memory, swap, file systems, last backup with the full time, open updates, restart needed and when the package list was refreshed), the alerts with time, program and service, and the pairing with address, port, host key type and fingerprint, the ID of this station on the host, the role, the group and the time of pairing.
- {reload} asks the hosts now and waits for their answers. The list stays usable meanwhile. In the view of a host it reads the proposals again as well.
- {search} filters the list by host and by group name, {back} closes the view or clears the filter.
- {ctlgroup} puts the host into a group. With groups the list stands in sections, see Groups.
- {ctlmove} in the view of a host moves stacks of it to another host, {ctlmoves} lists the moves, see Moving stacks.
- {ctlprofile} sends a profile to one or more hosts, assigned directly where permitted, else as a proposal, see Sending a profile.
- {ctlroute} sets how this host reaches the host: directly, over qrelay or both. The column Way shows the one used last, see Way to the host.

The panel Stacks of the view of a host lists the stacks the host reported: name, the engine only when it is not the system one (it stands out then), the state (failing in red, blocked and pending in the warning colour) and below it the versions, with "update to" and the version an update within the rule goes to, and the last run with its result and time. A stack with several image variables shows each by name in the same line. The list scrolls with {down} and {up}; any number of stacks stays usable, because the stack for a proposal is chosen in the form. A host that is not reached has no stacks to show, a host of an older version says so and "not available" stands in the list. A note says when the list is incomplete because a deploy service of the host did not answer, or is cut because the host has more stacks than it reports. With the role read this station only sees the stacks. With the role propose, {stackrestart}, {stackupdate} and {deploy} change a stack, as a proposal or directly where the host permits it. Below each stack stands what runs there directly, see Proposals.

The view of a host also has a panel Backup keys. If the host was paired with the backup keys kept, the panel lists each backup target of the host with "kept since" and the time, or "open" while the host has not yet encrypted that key for this station. For an open key, run `sudo qhost backup target keep-keys` on that host, or choose "keep keys" under Backups, targets. "Not kept" means the pairing was made without it, and "older version" that the host is too old to offer it. A pairing made before this version keeps nothing: remove it and invite this station again.

{ctlshowkeys} shows the kept backup keys of the marked host in plain text, also when the host cannot be reached, which is what it is for after a host was lost. sudo asks for your password, then the keys stay on the screen until you close the message. The journal and the action log record only that they were shown. The keys open the repositories of the targets, not their address or access: save those yourself.

{ctldevice} brings another control station to these hosts, or the hosts of another one here, see Add a device.

An empty list means no host is coupled yet. Couple one under Host > Control stations with "pair with a host": the host gives you an invitation to paste there.

{menu} and a name go to another area and {quit} leaves.

Details: `qhost help areas`, `qhost control hosts --help`.
