---
title: Filter the system log
order: 2
keywords: [filter, logs, journal, service, severity, since, until, text]
screens: ["title:title.logsfilter"]
---
# Filter the system log

The form chooses what the full view of Logs shows. An empty field limits nothing.

- Service: the systemd unit, such as `ssh.service` or `ssh`.
- Severity: errors only, warnings and errors, notices and more severe, or everything.
- Since and Until: a duration back from now, such as `30m` or `2h`, or a time such as `2026-01-02T15:04:05Z`. Since empty means the last 24 hours, Until empty means now. {reload} on the summary reads it for the same period.
- Text: a part of the message or of the service, upper and lower case alike.
- {next} and {prev} move between the fields, {left} and {right} step through a choice.
- {save} reads the first page with `sudo qhost logs --full` and these values. A value qhost does not take stays in the form with its reason. {back} discards the form.
