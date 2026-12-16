---
title: Proposals
order: 20
keywords: [proposal, propose, updates, recipe, restart service, withdraw, role propose, reason, control station]
screens: ["title:title.ctlupdates", "title:title.ctlrecipe", "title:title.ctlservice", "title:title.ctlwithdraw"]
---
# Proposals

In the view of a host, the section Proposals lists what this station proposed there: the time, the change in words and its state. The host answers each time when you open the view and on {reload}. Nothing is kept here.

A proposal changes nothing by itself. An administrator on that host reads it, with your reason, and applies it or rejects it. That host checks it with its own rules and may refuse it. An open proposal expires after 14 days.

The keys appear only when the host gave this station the role propose:

- {ctlupdates} proposes to install all available updates.
- {ctlrecipe} proposes to install a software recipe with its default settings. Only recipes that need no settings and no secret are offered.
- {ctlservice} proposes to restart one service, by its full name such as nginx.service. It does not restart the host.
- {ctlwithdraw} closes an open proposal of this station. One that an administrator decided stays as it is.

Each form has an optional reason of at most 500 characters. {save} leads to a question that names the host. Only {yes} sends it, and it is sent once.

States: open, applied, rejected (with the reason of the administrator), failed, withdrawn and expired. Why a change failed is shown on that host only.

If no clear answer comes back, the proposal may have arrived. It is never sent again by itself: look in the list first.

With the role read, this station can only look. An administrator of that host removes it under Host > Control stations and invites it again with the role propose, then you pair again.

Details: `qhost control propose --help`, `qhost control proposals --help`.
