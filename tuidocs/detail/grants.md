---
title: Grants of a stack
order: 12
keywords: [grant, withdraw, sudo, user, control station, fingerprint, expiry, action]
screens: ["title:title.grant", "title:title.grantremove"]
---
# Grants of a stack

A grant lets a user, and every agent working under the account of that user, do one action on this stack without sudo, or a control station do it without an approval.

- {grantadd} opens a form. {next} and {prev} move between the fields: Who (a user, or a control station with the role propose), Action (restart the stack, restart a container, check for updates or update the stack), Last day (YYYY-MM-DD, valid until the end of that day in UTC, empty means no expiry) and, where there is such a station, the fingerprint of its key, which you read on the control station itself (station_key in `qhost control allowed`) and which this host never offers. Leave it empty for a user.
- {save} checks the day and opens a question that shows the sudo command, whether the stack has a backup and a check set up and, for an update, that it commits and pushes to the source. {yes} grants, {no} or {enter} cancels.
- {back} discards the form and asks first when something changed.
- {grantremove} opens the list of the grants, and choosing one opens its question. {yes} withdraws it, and the user and every agent need sudo for this again, or the control station an approval. {no} or {enter} cancels.

A user needs access to Qatlas Host to hold a grant. Without such a user and without such a station a message says so. Allowing a control station every action on all stacks of a rootless instance is done in its Permissions under Host > Control stations.
Granting the same action again replaces the expiry.
The Grants panel marks a grant as valid or says why it is not: expired, the stack is gone, the account changed, the key of the station changed or the station is not coupled.

Details: `qhost help grants`, `man qhost-grant-add`.
