---
title: Notifications
order: 4
keywords: [notifications, channels, webhook, slack, telegram, smtp, events, test, instance]
screens: ["deployment/notifications", "title:title.notify", "title:title.notifydetail", "title:title.notifyedit"]
---
# Notifications

This page lists the notification channels with name, type, events and target. A channel reports events of a deploy service.

- {up} and {down} choose a channel.
- {new} adds a channel in two steps. The first form asks for Name, Type (webhook, slack, telegram or smtp) and Events. {enter} opens the list of the types, {toggle} ticks an event, and none ticked means all but proposal-submitted. {save} moves on to Settings of the channel, which asks for what the type needs, for the Immediate events (events this channel gets at once, in addition to rollback-failed and recovery-failed, which always go at once; a webhook has none, as it gets every event at once) and for Send logs (off by default; on adds the last 10 log lines of each container that was not ready to rolled-back and rollback-failed, which can contain secrets of the applications and leave the host). {next} and {prev} move between the fields, {save} checks the form, {back} discards it.
- An smtp channel can also give its emails an own look, all of it optional: Sender name (the display name of the sender), Accent color (#rrggbb), Logo (the path of a PNG or JPEG file on this host, at most 32 KiB and 1024 by 1024 pixels; the service keeps a copy) and Footer (one line at the end). Without them the emails look as before. The test message shows the look.
- The last {save} asks to add the channel. {yes} adds it, {no} cancels.
- {edit} changes the chosen channel: its events, Immediate events and the settings of its type that are no secret, and the own look of an smtp channel. A stored logo shows as set; keep it to leave it, or empty the field to remove it, as with the other look fields. Untouched fields stay as stored, none ticked leaves the stored list as it is, and the secret parts stay as they are and are not asked for. {save} asks to change the channel, {yes} changes it.
- {test} asks to send one short test message through the chosen channel, without retries. {yes} sends it.
- {delete} asks to remove the chosen channel with its stored secrets. {yes} removes it.
- Above the list the page says whether this deploy service follows the channels of the host. A service that follows hands its events to the host service and sends none through its own channels, which stay as they are and rest; a new service of the system engine follows, the instance of a rootless engine keeps its own channels. {followhost} asks to switch it, {yes} switches it. Switching needs root, so without it the question shows the `sudo qhost notify follow` command that runs it. The channels of the host are in Settings > Host channels.
- {instance} chooses the deploy service whose channels the page shows, where several exist. {reload} reads the list again.

## When a message is sent

- Important events go out at once: a rollback or a repair that failed. A webhook gets every event at once, one message each.
- A slack, telegram or smtp channel collects all other events. From the first one on it waits 5 minutes, the same for every channel, then sends what came in as one message with a table of subject, state and time (UTC).
- What settles in those 5 minutes drops out of the table. A container that failed and runs again, or a stack that was not ready and is ready again, is no news after all, and the message only counts how many events were left out. If nothing is left, no message is sent.
- The events of a run, such as deployed or run failed, always stay in the table.
- resource-limit-near is collected like the rest: a container stayed at 80% of a limit or more for 10 minutes, or the limit of its processes refused a process. It comes once for each container, resource and limit while the situation lasts, also across a restart of the deploy service, with the peak, the limit and a suggested limit for the compose file. A container without a limit sends nothing.
- recurring-failure comes when a container failed on at least 3 days of a week at the same time of day. From then on its single failures no longer come one by one on any channel but as a summary every 7 days, until 7 days pass without one. If the restarts do not help (recovery-failed) or the stack stays not ready for 15 minutes, that is still reported. Select it together with container-failed, or these failures stay silent.
- stopped-outside is collected like the rest: containers of a stack were stopped or removed outside Qatlas Host. It comes once for each stop, is no failure and has no message when they run again.
- stacks-held is collected like the rest: a limit holds back new stacks of a source. It comes once for each incident and names the source, the number and the limit.
- proposal-submitted is collected like the rest (a webhook gets each at once): an agent or a control station stored a new proposal. The message counts the new proposals and names for each the kind, the sender, the stack or area and when it expires, and says to decide in Overview > Proposals. It never holds the reason or the content of a proposal. It is off unless you tick it, also for channels that exist: none ticked and a channel that selected every event before do not include it.
- Immediate events add events this channel gets at once, so you do not wait 5 minutes for them. Collected events are kept in memory only: when the deploy service stops it sends them first.

The secret parts of a channel are hidden and never shown again.

Details: `qhost help notifications`, `man qhost-notify`.
