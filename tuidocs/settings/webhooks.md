---
title: Webhooks
order: 5
keywords: [webhooks, receiver, address, listen, proxy, set up]
screens: ["settings/webhooks", "title:title.hook", "title:title.hooklisten"]
---
# Webhooks

This tab shows the webhook receiver: whether it is not set up, running or not running, its address and the number of hooks. A hook itself is added to a stack in the stack detail, never here.

- {new} sets the receiver up, only while there is none. Nothing changes for the stacks. {yes} sets it up, {no} cancels.
- {edit} opens Address of the webhook receiver with one field, written host:port with a port from 1025 to 65535. {save} checks it, {back} discards it. The same address as now is refused.
- Saving asks to let the receiver listen there. {yes} confirms.
- {reload} reads the state again.

An address that is not local gets a warning, because the receiver speaks plain HTTP and a reverse proxy should provide HTTPS.

Details: `qhost help hook-setup`, `man qhost-hook-service`.
