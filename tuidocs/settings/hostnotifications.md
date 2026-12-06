---
title: Host channels
order: 7
keywords: [host, channels, notifications, webhook, slack, telegram, smtp, events, test]
screens: ["settings/hostnotifications"]
---
# Host channels

This tab lists the notification channels of the host itself. They belong to the host service and work on a host without a deploy service. The channels of a deploy service are on Notifications.

- {up} and {down} choose a channel.
- {new} adds a channel, {edit} changes the chosen one, {test} sends one test message through it and {delete} removes it with its stored secrets. The forms and questions are those of Notifications.
- Without root, the question shows the `sudo qhost notify` command that runs. A proposal of an agent for a channel of the host is approved on System, Proposals.
- {reload} reads the list again.

The secret parts of a channel are hidden and never shown again.

Details: `qhost help notifications`, `man qhost-notify`.
