---
title: Deciding several proposals
order: 9
keywords: [proposals, several, tick, approve, reject, sudo]
screens: ["title:title.batchapprove", "title:title.batchreject", "title:title.batchresult"]
---
# Deciding several proposals

The question names each ticked proposal. A proposal left out is named with the reason: it changed since you ticked it, it is not open any more, it is a free command or approving it needs your input. Free commands and proposals that need an input can only be rejected together.

The line of a proposal does not show its full effect. Only its own view does.

- {yes} confirms. Without root, the sudo password is asked once.
- {no} cancels and changes nothing.
- {up} and {down} scroll the list.

Approvals run one after another in the order of the list, each bound to the state you ticked. The first failure stops the rest, which stays open. Only for the proposals of Qatlas Host itself after a suspected break-in, one that a safety rule refuses does not stop the others of Qatlas Host. A change of the host that waits for a confirmation from a new login stops it as well. The result says what was approved, failed, skipped and not attempted.

Details: `qhost help proposals`, `man qhost-proposal-approve`.
