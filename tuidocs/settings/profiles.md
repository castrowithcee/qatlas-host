---
title: Profiles
order: 8
keywords: [profiles, profile, layer, base, role, deviation, assign, remove, wanted state, building block]
screens: ["platform/profiles", "title:title.profileassign", "title:title.profileremove"]
---
# Profiles

A profile says what a host should look like. It belongs to one of three layers, and the layer says where a part of the wanted state comes from: base is what every host needs, role is the purpose of the host, and deviation is what only this host has differently or additionally. This tab lists the three layers, whether each has a profile, and below them the wanted state per building block with the layer it comes from.

- {new} asks for a layer and the path of a profile file, checks the file, then asks with the exact command before it assigns the profile. A layer has one profile, so assigning replaces the one it has.
- {delete} asks for a layer that has a profile and, after the question with the command, removes it. The journal on Host > Changes can undo it.
- {reload} reads the profiles again.
- {yes} confirms a question and {no} cancels. A change needs root, so a further question follows when you are not root.

A higher layer that holds a building block replaces it as a whole: nothing of the lower layer's block stays, not even a list entry. So each block comes from exactly one layer. The ports of the firewall mean exactly these ports, everything else is closed. A list of recipes means at least these recipes: qhost never removes a recipe because a profile does not name it.
A file with a password, or one that does not fit the format, is refused and nothing is written. A profile on the host that cannot be read is shown as a problem; replace or remove it.
An assigned profile changes nothing on the host by itself.

Details: `qhost help profiles`, `qhost profile show`.
