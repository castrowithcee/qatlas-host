---
title: Webhooks of a stack
order: 11
keywords: [webhook, hook, address, receiver, trigger]
screens: ["title:title.hookadd", "title:title.hookremove", "title:title.hooksecret"]
---
# Webhooks of a stack

A webhook is a secret address. A POST call of it, without content, makes Qatlas Host check the stack.

- {hookadd} asks whether to give the stack a webhook. {yes} creates it, {no} or {enter} cancels. A dialog then shows the new address, {no} or {enter} closes it.
- {hookremove} opens the list of the hooks of the stack, and choosing one opens its question. {yes} removes it, {no} or {enter} cancels.

Both keys work once a webhook receiver is set up under Deployment > Webhooks. A hook acts only with the update trigger Polling or Webhook only, and the panel warns while the trigger is Maintenance window.
The new address appears once and not again, so copy it first.
A removed hook stops working within ten seconds, and this cannot be undone. A stack without hooks gets a message instead of the list.

Details: `qhost help hook-setup`, `man qhost-hook-add`.
