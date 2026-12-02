---
title: Approving a proposal
order: 2
keywords: [approve, apply, confirm, sudo, host key, engine]
screens: ["title:title.propapprove"]
---
# Approving a proposal

This question starts with the reason of the submitter, when there is one, and asks whether to approve the proposal and apply the changes shown below it.

- {yes} confirms the step.
- {no} cancels and changes nothing.
- {up} and {down} scroll the details.

Approving a stack folder can take several steps first: a continue question after the inspection, the engine when the host has more than one, and whether to trust the host key of the server. Each step names what follows and can be cancelled.
If the state changed while you decided, a message says that nothing was applied. If the working copy of the stacks stays busy for 20 seconds or the stack has uncommitted changes, the proposal stays open with the reason as its note, and you can approve it again later.
Without root, the command to run through sudo is shown and the sudo password is asked.

Details: `qhost help proposals`, `man qhost-proposal-approve`.
