---
title: Schedule
order: 3
keywords: [schedule, anchor, gap, days, duration, time zone, backup, deployment, host updates, host window]
screens: ["platform/schedule", "title:title.schedule"]
---
# Schedule

This page is the schedule of the host, with or without Deployment. It has three places one gap apart: Backup at the anchor, Deployment and Updates of the host. A place without a task says not set up yet. If the schedule cannot be read, for example without the group `qhost`, the page says why and offers no form.

The page is the form of the schedule. Typing starts after down or a click into the form, or on {edit}. The fields are:

- Anchor (HH:MM, the start of the backup) and Gap (15m to 8h between two places).
- Days (daily, or weekdays such as mon,thu) for every place.
- Duration (1m to 12h) of the place Deployment, and Time zone (local or an IANA name).

{save} asks with the old and the new value, {back} discards the changes. Only changed values are sent, and a form without a change is refused. The maintenance window of the host follows the place Deployment within seconds.

Details: `qhost schedule --help`.
