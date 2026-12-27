---
title: All proposals
order: 3
keywords: [proposals, overview, approve, reject, filter, area, sender, control station]
screens: [overview/proposals, title:title.propfilter]
---
# All proposals

Overview > Proposals lists the proposals of the host service and of every deploy service in one place. Host > Proposals and Deployment > Proposals show the same proposals, each for its area.

Open proposals come first, the one that expires earlier on top. A row shows the area, the kind, who sent it ("Qatlas Host itself" for a countermeasure after a suspected break-in), the reason as their text, when it expires and its state.

- {up} and {down} choose a row, {search} filters by what you type and {back} clears it.
- {enter} opens the proposal the way its area does.
- {filter} narrows the list to Host or Deployment and to one user or control station.
- {approve} and {reject} decide the marked open proposal of the host right in the list. A proposal of a deploy service is decided in its view.
- {toggle} ticks an open proposal. A device or a profile of a control station takes no tick, it is decided on its own. With ticks, {approve} and {reject} decide them together. A line above the list says how many are ticked.
- {reload} reads the proposals again.

After a decision the next open proposal of the list opens, in its order and filtering. When none is left the view closes and says so.

A service that does not answer is named above the list, which then shows the proposals of the others.

Details: `qhost help proposals`, `man qhost-proposal`.
