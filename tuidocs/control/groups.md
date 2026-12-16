---
title: Groups
order: 30
keywords: [group, groups, section, rename group, filter, order, control station]
screens: ["title:title.ctlgroup", "title:title.ctlgrouprename"]
---
# Groups

A group puts hosts of one circle together in the list of Control, such as your own, those of a customer or of your family. A group only orders the list of this control station. It is never sent to a host, it gives nobody a right, and no host learns which group it is in.

- {ctlgroup} puts the marked host, or the host of the open view, into a group, out of any group, or into a new group. Choose "a new group" and type its name in the field below. A group exists as long as a host belongs to it.
- {ctlgrouprename} renames the group of the marked host or the marked group line. The new name counts for every host of the group. A name that another group has is refused.

A name has 1 to 40 characters, none that cannot be printed. Both keys ask first and show the exact command, `sudo qhost control group`, because this host saves the groups with the pairings and only an administrator may change them.

As long as no host has a group, the list stays flat. Otherwise the hosts stand under their group, and hosts without one under "Without a group". {enter} folds a group line. On a group line only {ctlgrouprename} works, because no host is marked there. {search} finds a group by its name as well, so typing a group name shows only its hosts.

Details: `qhost control group --help`, `qhost control hosts --help`.
