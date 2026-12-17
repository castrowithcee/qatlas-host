---
title: Remove a stack
order: 5
keywords: [remove, delete, stack, volume, data, port, firewall, confirm]
screens: [title:title.stackremove]
---
# Remove a stack

This removes a stack for good, with its data. It cannot be undone: the data, the volumes and the backups before updates are deleted, and nothing brings them back. It is offered from Stacks and the stack detail with {stackremove}, also for a stack whose folder already left the repository. A stack of a rootless engine is refused: only the system engine is supported.

It goes in steps, and each can be cancelled:

- A question first reads the plan with `qhost stack remove --plan`. It changes nothing.
- A sheet shows what goes, the uncommitted changes that are lost, what stays and the open ports. If something keeps the stack from being removed, the sheet names it and the removal is not offered.
- {yes} on the sheet continues to the form. Type the name of the stack there; only the exact name takes the form. Each port that no other stack publishes has a choice of its own, preset to stay open.
- The last question shows the exact command, `sudo qhost stack remove` with the name, the fingerprint of the plan and each port to close. {yes} runs it.

What goes: the containers, the volumes and networks of the stack, its folder with the data and secrets.env, its settings file in one commit that is pushed, its routes, webhooks, grants, dumps and backups before updates. What stays: the runs with their logs, the Git history, the states on backup targets, images, and volumes or paths that others use.

If the removal stops half way, a question names the parts that are not done and offers the same command again. It plans only what is left.

Details: `qhost help stack-removal`, `man qhost-stack-remove`.
