---
title: The hosts
order: 20
keywords: [control, hosts, reachable, unreachable, host key, load, alerts, backup, updates, backup keys, group, qrelay, way]
screens: [control, "title:title.ctlshowkeys", "title:title.ctlkeysshown", "title:title.ctlgroup", "title:title.ctlgrouprename", "title:title.ctlroute"]
---
# The hosts

The list has one line per host this control station is paired with: its name, its state, the version of qhost there, the load, the stacks that fail, the alerts of the last day, the last backup and the open updates. "Not available" means that the host is of an older version. Problems show in the warning colour.

- **reachable**: the last query got an answer.
- **not checked yet**: no query has finished since you unlocked the control station.
- **waiting for admission**: the host came with the list of another control station and has not let this one in yet, see Add a device.
- **unreachable**, with the cause. The view of the host names the next step.

While it is unlocked, the control station asks each host over SSH every 5 minutes and sends only fixed read questions. Before it logs in, it compares the host key with the one saved when the host was paired. If the key differs, nothing is sent.

- {enter} opens the view of the marked host with its readings, stacks, alerts, proposals, backup keys and the pairing.
- {reload} asks the hosts now. The list stays usable meanwhile.
- {search} filters the list by host and by group, {back} closes the view or clears the filter.
- {ctlmove} in the view of a host moves stacks of it to another host, {ctlmoves} lists the moves, see Moving stacks.
- {ctlprofile} sends a profile to one or more hosts as a proposal, see Sending a profile.
- {ctlgroup} puts the host into a group, {rename} renames a group. A group only orders this list, no host learns of it.
- {ctlroute} sets how the host is reached: directly at its address, over qrelay or both. qrelay connects machines that cannot reach each other, and its client must run on this computer too. A wrong host key ends the connection on either way.
- {ctlshowkeys} shows the backup keys this control station keeps of the host, in plain text, also when the host cannot be reached. That is what they are for after a host was lost. They open the repositories of the backup targets, not their address or access: save those yourself.
