---
title: Proposals
order: 20
keywords: [proposal, propose, updates, recipe, restart service, stack, restart stack, update stack, deploy stack, withdraw, role propose, reason, control station]
screens: ["title:title.ctlupdates", "title:title.ctlrecipe", "title:title.ctlservice", "title:title.ctlwithdraw", "title:title.ctlstrestart", "title:title.ctlstupdate", "title:title.ctlstdeploy"]
---
# Proposals

In the view of a host, the section Proposals lists what this station proposed there, the proposals to the host and those for its stacks together, the newest first: the time, the change in words and its state. The host answers each time when you open the view and on {reload}. Nothing is kept here.

A proposal changes nothing by itself. An administrator on that host reads it, with your reason, and applies it or rejects it. That host checks it with its own rules and may refuse it. An open proposal expires after 14 days.

The keys appear only when the host gave this station the role propose:

- {ctlupdates} proposes to install all available updates.
- {stackrestart} proposes to restart all containers of a stack, {stackupdate} to update a stack to the versions its update rule allows, and {deploy} to roll a stack out from its repository. The form lists the stacks the host reported, with their engine when it is not the system one. Update offers only stacks for which the host reports an update, and is missing while there is none. The keys are those of the same actions in Deployment > Stacks.
- {ctlrecipe} proposes to install a software recipe with its default settings. Only recipes that need no settings and no secret are offered.
- {ctlservice} proposes to restart one service, by its full name such as nginx.service. It does not restart the host.
- {ctlwithdraw} closes an open proposal of this station, of either kind. One that an administrator decided stays as it is.

A proposal for a stack goes to the deploy service of the engine of the stack. On the host it appears in Overview > Proposals and Deployment > Proposals as from this control station, and approving an update shows the versions it would take. Nothing happens to the stack before an administrator there approves it.

Each form has an optional reason of at most 500 characters. {save} leads to a question that names the host. Only {yes} sends it, and it is sent once.

A note under the list says when the host does not list proposals for stacks (an older version), when older ones are left out or when a deploy service did not answer, so the list may be incomplete.

States: open, applied, rejected (with the reason of the administrator), failed, withdrawn and expired. Why a change failed is shown on that host only.

If no clear answer comes back, the proposal may have arrived. It is never sent again by itself: look in the list first.

With the role read, this station can only look. An administrator of that host removes it under Host > Control stations and invites it again with the role propose, then you pair again.

Details: `qhost control propose --help`, `qhost control proposals --help`.
