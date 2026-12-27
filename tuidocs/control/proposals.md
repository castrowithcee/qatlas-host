---
title: Proposals
order: 20
keywords: [proposal, propose, updates, recipe, restart service, stack, restart stack, update stack, deploy stack, withdraw, role propose, reason, control station]
screens: ["title:title.ctlupdates", "title:title.ctldirectupdates", "title:title.ctlrecipe", "title:title.ctlrecipeset", "title:title.ctlservice", "title:title.ctldirectservice", "title:title.ctlwithdraw", "title:title.ctlstrestart", "title:title.ctlstupdate", "title:title.ctlstrunrestart", "title:title.ctlstrunupdate", "title:title.ctlstcontainer", "title:title.ctlstcheck", "title:title.ctlstdeploy"]
---
# Proposals

In the view of a host, the section Proposals lists what this station proposed there, the proposals to the host and those for its stacks together, the newest first: the time, the change in words and its state. The host answers each time when you open the view and on {reload}. Nothing is kept here.

A proposal changes nothing by itself. An administrator on that host reads it, with your reason, and applies it or rejects it. That host checks it with its own rules and may refuse it. An open proposal expires after 14 days.

The keys appear only when the host gave this station the role propose:

- {ctlupdates} installs all available updates or only refreshes the package list: directly where the host permits it, else as a proposal. Security updates alone are offered only where the host permits them, because they have no proposal. The host is never restarted.
- {stackrestart} restarts all containers of a stack and {stackupdate} updates a stack to the versions its update rule allows, directly where the host permits it (see Actions on stacks), else as a proposal; {deploy} proposes to roll a stack out from its repository. The form lists the stacks the host reported, with their engine when it is not the system one. Update offers only stacks for which the host reports an update, and is missing while there is none. The keys are those of the same actions in Deployment > Stacks.
- {ctlrecipe} installs a software recipe or sets up the one that is installed on the host. A recipe with settings shows them in a second form. Secret ones never appear, an administrator enters them on the host. A recipe marked as direct runs directly, every other one becomes a proposal.
- {ctlservice} restarts one service, by its full name such as nginx.service: directly where the host permits it (see Permissions), else as a proposal. It does not restart the host.
- {ctlwithdraw} closes an open proposal of this station, of either kind. One that an administrator decided stays as it is.

A proposal for a stack goes to the deploy service of the engine of the stack. On the host it appears in Overview > Proposals and Deployment > Proposals as from this control station, and approving an update shows the versions it would take. Nothing happens to the stack before an administrator there approves it.

Each form has an optional reason of at most 500 characters. {save} leads to a question that names the host. Only {yes} sends it, and it is sent once.

## Permissions and direct actions

The view of a host has a panel Permissions. It lists what that host lets this station run without an approval, read from the host when you open the view and on {reload}, and the fingerprint of the key of this station, which an administrator of that host enters under Host > Control stations > Permissions to turn a group on. A host of an earlier version knows no permissions. The groups are:

- services restarts services, except those the access to the host or its protection depends on.
- updates installs updates and refreshes the package list.
- recipes installs and sets up recipes from a fixed list of Qatlas Host. None of them has a secret, and no port is opened. The message at the end names the ports a recipe needs.

When you install a recipe, a setting you leave at its default is not sent, and the host takes its default. When you set one up, this station does not know what is set there now: the form shows the defaults, all of them are sent, and they replace every setting on the host. If a file of the recipe was changed by hand there, a direct run changes nothing and says so.

The form and the question say before anything is sent whether the action runs directly or becomes a proposal. A direct action asks first and then runs the `sudo qhost control propose` command it shows with `--confirm`. It is sent once, and the view waits for the outcome, up to 2 minutes for a service and up to 15 minutes for updates and recipes. The host decides again: if it wants an approval after all, a proposal is sent and a message says so. Security updates alone are then not sent at all. If the outcome is unclear, look in the list or at the host before you send it again. Where a proposal was announced, nothing runs directly.

The section Proposals also lists the direct actions the host still keeps for this station, for up to 7 days: running, done, failed or unclear, with a short reason where there is one, the ports a recipe needs and whether the host needed a restart. More about a failure is shown on that host only.

## Actions on stacks

An administrator of a host, with sudo, can permit this station single actions on a stack, or all of them for every stack of the system engine with the group stacks. An admin with sudo on a rootless instance allows the stacks of that instance. The panel Stacks names under each stack what runs there directly, and `qhost control allowed` does so on the command line.

- {stackrestart} restarts a stack and {stackupdate} updates it within its update rule. The view reads again from the host what it permits, and the question says whether the action runs directly or becomes a proposal. {deploy} is always a proposal.
- {ctlcontainer} restarts one container, chosen among the names the host gives, and {ctlcheck} checks a stack for updates again. Both appear only where the host permits them, because they have no proposal.

A direct action asks first, is sent once and is followed until it ends, up to 15 minutes for an update. It is never repeated or turned into a proposal by itself: if the host refuses it, nothing ran. An accepted action can still fail because the permission is gone when its turn comes. If the outcome is unclear, look in the list or at the host before you send it again. A host of an earlier version permits nothing on stacks.

A note under the list says when the host does not list proposals for stacks (an older version), when older ones are left out or when a deploy service did not answer, so the list may be incomplete.

States: open, applied, rejected (with the reason of the administrator), failed, withdrawn and expired. Why a change failed is shown on that host only.

If no clear answer comes back, the proposal may have arrived. It is never sent again by itself: look in the list first.

With the role read, this station can only look. An administrator of that host removes it under Host > Control stations and invites it again with the role propose, then you pair again.

Details: `qhost control propose --help`, `qhost control proposals --help`.
