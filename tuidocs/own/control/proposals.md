---
title: Proposals
order: 40
keywords: [proposal, propose, updates, recipe, restart service, stack, withdraw, role propose, reason]
screens: ["title:title.ctlupdates", "title:title.ctlrecipe", "title:title.ctlservice", "title:title.ctldirectservice", "title:title.ctlwithdraw", "title:title.ctlstrestart", "title:title.ctlstupdate", "title:title.ctlstdeploy"]
---
# Proposals

The view of a host lists what this control station proposed there, the newest first. The host answers each time you open the view and on {reload}.

A proposal changes nothing by itself. An administrator on that host reads it with your reason and applies or rejects it. An open proposal expires after 14 days.

The keys appear only when the host gave this control station the role propose:

- {ctlupdates} proposes to install all available updates.
- {stackrestart}, {stackupdate} and {deploy} propose to restart a stack, to update it within its update rule or to roll it out from its repository. Update is missing while the host reports none.
- {ctlrecipe} proposes to install a software recipe with its default settings.
- {ctlservice} restarts one service, by its full name such as nginx.service: directly where the host permits it, else as a proposal.
- {ctlwithdraw} closes an open proposal of this control station.

Each form has an optional reason. It leads to a question that names the host. Only {yes} sends it, and it is sent once. If no clear answer comes back, the proposal may have arrived: look in the list before you send it again.

## Permissions and direct actions

The view of a host shows what that host lets this control station run without an approval, and the fingerprint of the key of this control station, which an administrator there enters under Host > Control stations > Permissions to turn a group on. A host of an earlier version knows no permissions. So far only the restart of a service can be permitted.

The form and the question say before anything is sent whether the action runs directly or becomes a proposal. A direct action asks first, is sent once and waits up to 2 minutes for the outcome. If the host wants an approval after all, a proposal is sent and a message says so. If the outcome is unclear, look in the list or at the host before you send it again.

The section Proposals also lists the direct actions the host still keeps, for up to 7 days.

With the role read, this control station can only look. An administrator of the host removes it there under Host > Control stations and invites it again with the role propose. Then pair again.
