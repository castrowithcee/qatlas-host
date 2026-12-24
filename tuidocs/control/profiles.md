---
title: Sending a profile
order: 42
keywords: [profile, send, layer, base, role, deviation, hosts, group, Git repository, file, matched, password]
screens: [control/control/profilehosts, control/control/profilepick, control/control/profilepreview, control/control/profileresult, "title:title.ctlprofile", "title:title.ctlprofilesend"]
---
# Sending a profile

A profile says what a host should look like. This station proposes one for a layer to one or more coupled hosts. Each host gets a proposal of its own, and nothing changes there until an administrator applies it.

1. {ctlprofile} in the list or in the view of a host shows the hosts. {toggle} ticks one, the rows at the top tick all that take a profile or those of a group. A host with the role read or an earlier release says why it cannot be ticked. {enter} goes on.
2. The list shows the profiles that come with qhost, the files of the Git repository for profiles of this host (Settings > Profiles) and a file you name by its path. {enter} asks for the layer and an optional reason.
3. The next page shows the text of the profile and asks each host whether it takes it. {enter} sends it to those that do, after a question.
4. The last page has the result of each host: the proposal it keeps, or why it has none and what to do. A host that fails holds up no other.

A profile that does not fit the format or holds a password is not sent anywhere. Whether a host has a recipe that the profile names is decided by that host.

A host learns the layer, the text and your reason, never the origin or the path of the profile and nothing about other hosts.

Nothing is sent again by itself. If the result is unclear, look at the proposals of that host first. When you try again, tick only the hosts that are missing. {reload} asks the hosts again before you send, {back} goes one step back.

The section Proposals in the view of a host shows how it stands: open, rejected with the reason, matched, partly matched with the number of open differences, or approved without a result.
