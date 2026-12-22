---
title: Proposals
order: 40
keywords: [proposal, propose, updates, recipe, restart service, stack, withdraw, role propose, reason]
screens: ["title:title.ctlupdates", "title:title.ctldirectupdates", "title:title.ctlrecipe", "title:title.ctlrecipeset", "title:title.ctlservice", "title:title.ctldirectservice", "title:title.ctlwithdraw", "title:title.ctlstrestart", "title:title.ctlstupdate", "title:title.ctlstrunrestart", "title:title.ctlstrunupdate", "title:title.ctlstcontainer", "title:title.ctlstcheck", "title:title.ctlstdeploy"]
---
# Proposals

The view of a host lists what this control station proposed there, the newest first. The host answers each time you open the view and on {reload}.

A proposal changes nothing by itself. An administrator on that host reads it with your reason and applies or rejects it. An open proposal expires after 14 days.

The keys appear only when the host gave this control station the role propose:

- {ctlupdates} installs all available updates or only refreshes the package list: directly where the host permits it, else as a proposal. Security updates alone are offered only where the host permits them. The host is never restarted.
- {stackrestart} restarts a stack and {stackupdate} updates it within its update rule, directly where the host permits it, else as a proposal; {deploy} proposes to roll it out from its repository. Update is missing while the host reports none.
- {ctlrecipe} installs a software recipe or sets up the one that is installed on the host. A recipe with settings shows them in a second form, never a secret one. A recipe marked as direct runs directly, every other one becomes a proposal.
- {ctlservice} restarts one service, by its full name such as nginx.service: directly where the host permits it, else as a proposal.
- {ctlwithdraw} closes an open proposal of this control station.

Each form has an optional reason. It leads to a question that names the host. Only {yes} sends it, and it is sent once. If no clear answer comes back, the proposal may have arrived: look in the list before you send it again.

## Permissions and direct actions

The view of a host shows what that host lets this control station run without an approval, and the fingerprint of the key of this control station, which an administrator there enters under Host > Control stations > Permissions to turn a group on. A host of an earlier version knows no permissions. The groups are services (restart services), updates (install updates) and recipes (install and set up recipes from a fixed list of qhost). No port is opened, and the message at the end names the ports a recipe needs.

When you set up a recipe, this control station does not know what is set on the host now. The form shows the defaults, all of them are sent, and they replace every setting there. If a file of the recipe was changed by hand on the host, a direct run changes nothing and says so.

The form and the question say before anything is sent whether the action runs directly or becomes a proposal. A direct action asks first, is sent once and waits for the outcome, up to 2 minutes for a service and up to 15 minutes for updates and recipes. If the host wants an approval after all, a proposal is sent and a message says so. Security updates alone are then not sent at all. If the outcome is unclear, look in the list or at the host before you send it again.

The section Proposals also lists the direct actions the host still keeps, for up to 7 days, with a short reason where there is one, the ports a recipe needs and whether the host needed a restart.

## Actions on stacks

An administrator of a host, with sudo, can permit this station single actions on a stack, or all of them for every stack of the system engine with the group stacks. An admin with sudo on a rootless instance allows the stacks of that instance. The panel Stacks names under each stack what runs there directly, and `qhost control allowed` does so on the command line.

- {stackrestart} restarts a stack and {stackupdate} updates it within its update rule. The view reads again from the host what it permits, and the question says whether the action runs directly or becomes a proposal. {deploy} is always a proposal.
- {ctlcontainer} restarts one container, chosen among the names the host gives, and {ctlcheck} checks a stack for updates again. Both appear only where the host permits them, because they have no proposal.

A direct action asks first, is sent once and is followed until it ends, up to 15 minutes for an update. It is never repeated or turned into a proposal by itself: if the host refuses it, nothing ran. An accepted action can still fail because the permission is gone when its turn comes. If the outcome is unclear, look in the list or at the host before you send it again. A host of an earlier version permits nothing on stacks.

With the role read, this control station can only look. An administrator of the host removes it there under Host > Control stations and invites it again with the role propose. Then pair again.
