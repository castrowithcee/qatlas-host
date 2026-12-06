---
title: Notifications
order: 4
keywords: [notifications, channels, webhook, slack, telegram, smtp, events, test, instance]
screens: ["settings/notifications", "title:title.notify", "title:title.notifydetail", "title:title.notifyedit"]
---
# Notifications

This tab lists the notification channels with name, type, events, wait and target. A channel reports events of a deploy service.

- {up} and {down} choose a channel.
- {new} adds a channel in two steps. The first form asks for Name, Type (webhook, slack, telegram or smtp) and Events. {left} and {right} choose the type, {toggle} ticks an event, and none ticked means all. {save} moves on to Settings of the channel, which asks for what the type needs, for the Wait in seconds (60 for smtp, telegram and slack; a webhook is fixed at 0 and sends every event at once), for the Immediate events (rollback-failed and recovery-failed unless ticked otherwise; they never wait) and for Send logs (off by default; on adds the last 10 log lines of each container that was not ready to rolled-back and rollback-failed, which can contain secrets of the applications and leave the host). {next} and {prev} move between the fields, {save} checks the form, {back} discards it.
- The last {save} asks to add the channel. {yes} adds it, {no} cancels.
- {edit} changes the chosen channel: its events, Wait, Immediate events and the settings of its type that are no secret. Untouched fields stay as stored, none ticked leaves the stored list as it is, and the secret parts stay as they are and are not asked for. {save} asks to change the channel, {yes} changes it.
- {test} asks to send one short test message through the chosen channel, without retries. {yes} sends it.
- {delete} asks to remove the chosen channel with its stored secrets. {yes} removes it.
- Above the list the tab says whether this deploy service follows the channels of the host. A service that follows hands its events to the host service and sends none through its own channels, which stay as they are and rest; a new service of the system engine follows, the instance of a rootless engine keeps its own channels. {followhost} asks to switch it, {yes} switches it. Switching needs root, so without it the question shows the `sudo qhost notify follow` command that runs it. Host channels are on their own tab.
- {instance} chooses the deploy service whose channels the tab shows, where several exist. {reload} reads the list again.

The secret parts of a channel are hidden and never shown again.

Details: `qhost help notifications`, `man qhost-notify`.
