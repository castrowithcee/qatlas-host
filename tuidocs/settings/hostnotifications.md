---
title: Host channels
order: 7
keywords: [host, channels, vault, passphrase, recovery key, locked, notifications, webhook, slack, telegram, smtp, events, test]
screens: ["platform/hostnotifications", "title:title.vaultsetup", "title:title.vaultunlock", "title:title.vaultchange"]
---
# Host channels

This section of the settings lists the notification channels of the host itself. They belong to the host service and work on a host without a deploy service. The channels of a deploy service are on Deployment > Notifications.

- {up} and {down} choose a channel. {left} leads back to the sections. The buttons above the list run its actions with a click, wherever the focus is. Their keys act while the list has the focus. The context menu of a channel holds those that act on it.
- {new} adds a channel, {edit} changes the chosen one, {test} sends one test message through it and {delete} removes it with its stored secrets. The forms and questions are those of Notifications, and so is the rule for when a message is sent: important events at once, the rest collected for 5 minutes into one table, a webhook one message per event.
- Besides the events of Notifications, a channel of the host can select the events of the host itself, listed under Events of the host.
- Without root, the question shows the `sudo qhost notify` command that runs. A proposal of an agent for a channel of the host is approved on Host > Proposals.
- {reload} reads the list again. {search} searches the whole window of the settings, not this list.

The secret parts of a channel are hidden and never shown again.

## Events of the host

Only a channel of the host can select these events. Those marked "at once" go out at once, also to a channel that otherwise collects. The others are collected like the rest.

- **reboot-required**: the host needs a restart to use updates that are already installed. It is sent once for each time the host needs one, with the packages that ask for it. Restart the host on Host > Updates.
- **change-taken-back** (at once): a change made with a deadline was not confirmed from a new login in time and was taken back. The message that taking it back failed is sent the same way.
- **station-action**: a control station ran an action on this host without an approval, as you permitted it. The message names the station, the action, the service and how it ended.
- **oom-killed** (at once): the kernel ended a program because the memory was full, with the time, the program and the service it ran in.
- **service-failed** (at once): a system service is in the failed state. **service-recovered** (at once): that service is not failed any more. The Overview shows both and oom-killed until they are over.
- **resource-warning**: disk space or inodes of a file system, memory with swap or the CPU load stayed above its warning threshold for its hold time, or a disk is forecast to fill up within the horizon. There is one message for each situation, with the value, the threshold and the time. The thresholds are set on Monitoring > Alerts. **resource-critical** (at once): the same for the critical threshold. **resource-resolved**: the situation ended. A warning that was still waiting to be sent is dropped from the collection.
- **login-new-origin** (at once): someone logged in over SSH from an address that never logged in before.
- **login-root** (at once): someone logged in as root or as another account with the rights of root.
- **login-failures**: one address failed to log in over SSH 10 times within 10 minutes.
- **admin-added** (at once): an account was added to the administrators. **ssh-key-added** (at once): an account has a new SSH key that can log in. The message names the fingerprint, never the key.
- **root-access-added** (at once): there is a new account with the rights of root, or a new library that every program loads.
- **break-in-suspicion** (at once): someone logged in over SSH after many failed tries or after a ban of their address. Security > Unusual activity shows what you can do.
- **break-in-reaction** (at once): what Qatlas Host did by itself about a suspected break-in, with the end of a block and how to lift it. It comes only while the automatic reaction on Security > Unusual activity is on. A channel of the host that selected break-in-suspicion before receives it too.
- **autostart-added**: a service, timer or cron job is new or changed, and neither a package nor Qatlas Host set it up. While a break-in is suspected, it is sent at once.
- **program-changed** (at once): the daily comparison found program files that no longer match their package.
- **system-files-changed** (at once): the daily check found system files that are new, changed or deleted, and neither an update nor Qatlas Host did it. It comes only with the recipe `aide` installed.
- **port-opened**: a program listens on a new port that others can reach.
- **security-alert** (at once): the security check of the host has a new critical finding, such as no firewall. **security-finding**: the security check has a new important finding or note.
- **backup-failed** (at once): the regular backup of the host did not end well. The message names the target and the step that failed. **backup-done**: the regular backup ended well, with its duration and size.
- **backup-check-failed** (at once): the weekly check of the backups found a fault, so a restore may not work.

A channel that received every event before still receives these, but not proposal-submitted, which a channel gets only when it selects it.

## Vault

The line above the list shows the vault that encrypts the credentials of the host service, such as the secret parts of these channels.

- Without a vault, and with credentials stored unencrypted, a card says so, as it does for a locked vault. {vault} sets the vault up: you choose a passphrase twice and whether the host service opens the vault itself after a restart with a machine key that only root reads, or only a person does (strict). The recovery key appears once in the result. Keep it where the server does not hold it.
- A locked vault means the host's channels cannot send. {vault} opens it with the passphrase or the recovery key, pasted into a hidden field and handed on directly, never stored on the server.
- With an open vault, {vault} switches between the machine key and the strict way, changes the passphrase or replaces the recovery key. Each asks for the passphrase.
- While the vault still holds an X25519 key, a note says so and {vault} offers Renew keys: it asks for the passphrase, replaces the recovery key, shown once, and, unless the vault is strict, the machine key. The note then goes.
- Without root, the question shows the `sudo qhost vault` command that runs.

Details: `qhost help host-vault`, `man qhost-vault`.

Details: `qhost help notifications`, `man qhost-notify`.
