---
title: "9. Jobs, own units and system settings"
order: 29
keywords: [cron, systemd, units, sudo, host name, wireguard, sysctl]
screens: [backups/whole/services]
---
# 9. Jobs, own units and system settings

Brings cron jobs, kernel values, time zone, own lines of /etc/hosts and your own systemd units back. A unit whose program, file or account is missing stays off and is named, so bring the files first.

Not ticked are rules for sudo, WireGuard, the host name and changed settings of packaged services: they give rights, need the old server to be off or can stop a service.

Same on the command line: `sudo qhost backup restore-services`.
