---
title: Proposals
order: 8
keywords: [proposals, submitter, approve, reject, review]
screens: [deployment/proposals]
---
# Proposals

Proposals are changes that people without root submitted for you to review. Nothing changes on the host until you approve one.

- {up} and {down} choose a row.
- {enter} opens the proposal to read its content and effect.
- {search} filters the rows by what you type. {back} clears the filter.
- {toggle} ticks an open proposal. With ticks, {approve} and {reject} decide them together. A line above the list says how many are ticked.
- {reload} reads the list again.
- {menu} and a name go to another area and {quit} leaves.

Each row shows the kind, who submitted it (a person, or a control station as "control station <id>"), when, when it expires and its state: open, approving, applied, failed, rejected, withdrawn or expired. Only open proposals can be decided. A control station with the role propose may also propose a restart, an update or a deploy of a stack, as a proposal of the kind stack action; nothing happens to the stack before you approve it.
After the start, a notice tells you how many open proposals wait.

Details: `qhost help proposals`, `man qhost-proposal`.
