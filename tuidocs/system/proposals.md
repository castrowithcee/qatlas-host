---
title: Proposals
order: 12
keywords: [proposals, approve, reject, free commands]
screens: [host/proposals]
---
# Proposals

Administrators and agents can propose a change of the host. The list shows each proposal with its kind, who sent it, when, when it expires and its state.

- {up} and {down} mark a proposal, {search} filters the list. {back} clears the filter.
- {enter} shows the proposal with its change and commands.
- {approve} goes on to the approval of an open proposal. For a notification channel of the host it asks for the secret parts of the channel first; the proposal holds none.
- {reject} asks to reject an open proposal. {yes} rejects with sudo and {no} drops it.
- {toggle} ticks an open proposal. A device or a profile of a control station takes no tick, it is decided on its own. With ticks, {approve} and {reject} decide them together. A line above the list says how many are ticked.
- {reload} reads the proposals again.

Only open proposals can be decided. After a decision the next open proposal of the list opens. Overview > Proposals lists them together with those of the deploy services.
A proposal of free commands can be run only while Free proposals is on in Settings > General.
If the host or a proposal changed since the list was read, the page asks you to press {reload}.

Details: `qhost help host-tui`, `man qhost-proposal`.
