package helptopics

// The short form of the topic on notifications. The complete text is the topic's own constant, shown in the
// manpage and with --agent.

const notificationsShort = `A notification channel receives the events it selected. Without --engine the commands act on the channels of the host, which the host service keeps and which work without a deployment. --engine <id> names the deploy service whose channels are meant instead, as qhost credential does. A proposal of the kind host-notify-channel adds a channel of the host.

- Types: webhook (signed JSON), slack, telegram and smtp. Secrets are never an argument: they are asked for without echo or piped on standard input, stored as credentials and shown nowhere.
- Events: succeeded, failed, rolled-back, rollback-failed, not-ready, ready, container-failed, recovered, recovery-failed, stopped-outside, stacks-held, update-available, patch-available, check-failed, resource-limit-near and recurring-failure, and for a channel of the host also reboot-required (the host needs a restart), change-taken-back (a change of the host was taken back after its deadline), oom-killed (the kernel ended a process because the memory was full), service-failed and service-recovered (a system service failed or runs again), and the security events login-new-origin, login-root, login-failures, admin-added, ssh-key-added and port-opened (see qhost help notifications), backup-failed and backup-done (a run of the regular backup failed or ended well), resource-warning, resource-critical and resource-resolved (disk space, inodes, memory or CPU load run low, or a disk is forecast to fill up, and the situation ended), and security-alert (a new critical finding, always at once) and security-finding (a new important finding or note), station-action (a control station ran an action without an approval, as you permitted it), and for any channel proposal-submitted (a new proposal, collected, never with its reason or content).
- A channel of the host also gets the security report (the score, findings, unusual events, banned addresses and pending updates) once a day or a week: --report off|daily|weekly, weekly for a new or an existing channel. A channel of a deploy service has none.
- An smtp channel can give its emails an own look: --sender-name, --accent-color (#rrggbb), --logo (PNG or JPEG file, at most 32 KiB, copied into the state of the service) and --footer, all optional. qhost notify set removes one with an empty value, qhost notify test shows the look.
- Without --events a new channel receives all events but proposal-submitted (a new proposal of an agent or a control station), which a channel gets only when it selects it.
- rollback-failed and recovery-failed go out at once on every channel. A webhook gets every other event at once too. A slack, telegram or smtp channel collects the rest for 5 minutes from the first one and sends it as one message with a table of subject, state and time; what settles meanwhile, such as a container that fails and runs again, drops out, and without anything left nothing is sent. --immediate-events adds events a channel gets at once. --digest-wait is accepted and ignored.
- Container log lines go only with --send-logs, off by default: then rolled-back and rollback-failed carry the last 10 lines of each container that was not ready, and container-failed those of the failed container with the output of its last healthchecks. Without it no text of an application leaves the host, only values read from Docker. A password an application prints itself is not replaced, so turn it on only for a channel you trust.
- A deploy service follows the channels of the host or keeps its own. One that follows hands its events to the host service and sends none itself; its own channels stay and rest. A new service of the system engine follows, the instance of a rootless engine keeps its own. The update to this release copies the channels of the system engine to the host when the host has none, and lets that service follow. qhost notify follow [on|off] --engine <id> shows or switches it. The following of a rootless instance takes effect only after an administrator switches it on with sudo.
- qhost notify list needs no sudo for an administrator in the group qhost; add, set, remove, test and follow on or off need sudo.
- qhost notify set changes the settings of a channel without asking for its secrets again; only the flags given change something.
- Delivery runs in the background and is retried; a failing channel never delays or fails a run.

Examples:
- sudo qhost notify add ops --type webhook --events rolled-back,check-failed
- sudo qhost notify test ops

The complete text is in the manual: man qhost.`
