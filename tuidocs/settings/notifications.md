---
title: Notifications
order: 4
keywords: [notifications, channels, webhook, slack, telegram, smtp, events, test, instance]
screens: ["settings/notifications", "title:title.notify", "title:title.notifydetail"]
---
# Notifications

This tab lists the notification channels with name, type, events and target. A channel reports events of a deploy service.

- {up} and {down} choose a channel.
- {new} adds a channel in two steps. The first form asks for Name, Type (webhook, slack, telegram or smtp) and Events. {left} and {right} choose the type, {toggle} ticks an event, and none ticked means all. {save} moves on to Settings of the channel, which asks for what the type needs and for Send logs (off by default; on adds the last 10 log lines of each container that was not ready to rolled-back and rollback-failed, which can contain secrets of the applications and leave the host). {next} and {prev} move between the fields, {save} checks the form, {back} discards it.
- The last {save} asks to add the channel. {yes} adds it, {no} cancels.
- {test} asks to send one short test message through the chosen channel, without retries. {yes} sends it.
- {delete} asks to remove the chosen channel with its stored secrets. {yes} removes it.
- {instance} chooses the deploy service whose channels the tab shows, where several exist. {reload} reads the list again.

The secret parts of a channel are hidden and never shown again.

Details: `qhost help notifications`, `man qhost-notify`.
