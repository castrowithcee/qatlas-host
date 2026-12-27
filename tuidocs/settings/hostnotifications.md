---
title: Host channels
order: 7
keywords: [host, channels, vault, passphrase, recovery key, locked, notifications, webhook, slack, telegram, smtp, events, test]
screens: ["platform/hostnotifications", "title:title.vaultsetup", "title:title.vaultunlock", "title:title.vaultchange"]
---
# Host channels

This tab lists the notification channels of the host itself. They belong to the host service and work on a host without a deploy service. The channels of a deploy service are on Notifications.

- {up} and {down} choose a channel.
- {new} adds a channel, {edit} changes the chosen one, {test} sends one test message through it and {delete} removes it with its stored secrets. The forms and questions are those of Notifications, and so is the rule for when a message is sent: important events at once, the rest collected for 5 minutes into one table, a webhook one message per event.
- Besides the events of Notifications, a channel of the host can select reboot-required, change-taken-back, oom-killed, service-failed, service-recovered, resource-warning, resource-critical, resource-resolved and station-action. reboot-required: the host needs a restart to use updates that are already installed; it is sent once for each time the host needs one, with the packages that ask for it. Restart the host on Host > Updates. change-taken-back: a change made with a deadline was not confirmed from a new login in time and was taken back; it is sent at once, as is the message that taking it back failed. oom-killed: the kernel ended a program because the memory was full, with the time, the program and the service it ran in. service-failed: a system service is in the failed state; service-recovered: it is not failed any more. These three are sent at once, also to a channel that otherwise collects, and the Overview shows them until they are over. resource-warning: disk space or inodes of a file system, memory with swap or the CPU load stayed above its warning threshold for its hold time, or a disk is forecast to fill up within the horizon; one message for each situation, with the value, the threshold and the time. resource-critical: the same for the critical threshold; it is sent at once. resource-resolved: the situation ended, and a warning that was still waiting to be sent is dropped from the collection. The thresholds are set on Monitoring > Alerts. station-action: a control station ran an action on this host without an approval, as you permitted it; the message names the station, the action, the service and how it ended, and it is collected. break-in-reaction: what Qatlas Host did by itself about a suspected break-in, with the end of a block and how to lift it; it comes only while the automatic reaction on Security > Unusual activity is on, and is sent at once. A channel of the host that selected break-in-suspicion before receives it too. A channel that received every event before still receives these, but not proposal-submitted, which a channel gets only when it selects it.
- Without root, the question shows the `sudo qhost notify` command that runs. A proposal of an agent for a channel of the host is approved on Host > Proposals.
- {reload} reads the list again.

The secret parts of a channel are hidden and never shown again.

## Vault

The line above the list shows the vault that encrypts the credentials of the host service, such as the secret parts of these channels.

- Without a vault, and with credentials stored unencrypted, a card says so, as it does for a locked vault. {vault} sets the vault up: you choose a passphrase twice and whether the host service opens the vault itself after a restart with a machine key that only root reads, or only a person does (strict). The recovery key appears once in the result. Keep it where the server does not hold it.
- A locked vault means the host's channels cannot send. {vault} opens it with the passphrase or the recovery key, pasted into a hidden field and handed on directly, never stored on the server.
- With an open vault, {vault} switches between the machine key and the strict way, changes the passphrase or replaces the recovery key. Each asks for the passphrase.
- While the vault still holds an X25519 key, a note says so and {vault} offers Renew keys: it asks for the passphrase, replaces the recovery key, shown once, and, unless the vault is strict, the machine key. The note then goes.
- Without root, the question shows the `sudo qhost vault` command that runs.

Details: `qhost help host-vault`, `man qhost-vault`.

Details: `qhost help notifications`, `man qhost-notify`.
