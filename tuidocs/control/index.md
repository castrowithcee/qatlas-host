---
title: Control
order: 10
keywords: [control, control station, hosts, coupled, paired, reachable, unreachable, host key, fingerprint, load, alerts, backup, updates]
screens: [control]
---
# Control

The main point for the hosts this host is coupled to. It appears only while the purpose area control is on (`sudo qhost area on control`). The list only reads. Besides read questions, the host service sends only the new key of an open key swap (see below) and the proposals you send from the view of a host (see Proposals).

The list has one line per host: its name (the address, with the port when it is not 22), its state, the version of qhost, the load as a share of CPU, memory and the disk `/`, and the time of the last query. Alerts shows how many processes the host ended for lack of memory in the last 24 hours, or "not available" for a host of an older version that does not answer the question. Last backup shows the date and result of the last regular backup (ok, failed or incomplete, with "too old" when it is overdue), "off" when the backup is switched off or "none yet". Open updates shows how many updates are open, how many of them are security updates and whether a restart is needed, or "unsupported" for a host without a package manager qhost knows. Both show "not available" for a host of an older version that does not answer the question. Problems show in the warning colour.

- **reachable**: the last query got an answer.
- **not checked yet**: no query has finished since the host service started.
- **unreachable**, with the cause: no connection, host key changed, access refused, invalid answer or no answer in time.

The host service asks each host over SSH every 5 minutes, with the key of this host, and sends only fixed read questions: the version, the load, the alerts, the last backup and the open updates. The answer to the alerts holds only the time, the program and the service of each entry. The answer to the backup holds only when the last run ended and how. The answer to the updates holds only counts. No target, error text, stack name or package name is sent. Before it logs in, it compares the host key with the one saved when the host was paired. If the key differs, nothing is sent.

The column Key swap is empty while every host holds the current key of this station, and shows "open" for a host that still accepts only an older one, after a key replacement that could not reach it. The list then says so above it, and the view of the host repeats it in the panel Pairing. The host service moves such a host at its next contact, while the purpose area control is on, by sending only the public half of the new key over the forced command of the pairing. The next replacement of the key under Host > Control stations ({rekeystation}) moves it as well. Both sides record each swap with the id of the station, never a key.

If the key is lost or may be in other hands, replacing it does not help: whoever holds the old key could replace it too. On each host remove this control station under Host > Control stations and pair again with a new token.

- {enter} opens the view of the marked host: the state with the cause and the next step, the readings (cores, load, memory, swap, file systems, last backup with the full time, open updates, restart needed and when the package list was refreshed), the alerts with time, program and service, and the pairing with address, port, host key type and fingerprint, the ID of this station on the host, the role, the group and the time of pairing.
- {reload} asks the hosts now and waits for their answers. The list stays usable meanwhile. In the view of a host it reads the proposals again as well.
- {search} filters the list by host and by group name, {back} closes the view or clears the filter.
- {ctlgroup} puts the host into a group. With groups the list stands in sections, see Groups.

An empty list means no host is coupled yet. Couple one under Host > Control stations with "pair with a host": the host gives you an invitation to paste there.

{menu} switches to another area and {quit} leaves.

Details: `qhost help areas`, `qhost control hosts --help`.
