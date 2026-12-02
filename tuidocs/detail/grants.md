---
title: Grants of a stack
order: 12
keywords: [grant, withdraw, sudo, user, expiry, action]
screens: ["title:title.grant", "title:title.grantremove"]
---
# Grants of a stack

A grant lets a user, and every agent working under the account of that user, do one action on this stack without sudo.

- {grantadd} opens a form. {next} and {prev} move between the fields: User, Action (restart the stack, restart a container, check for updates or update the stack) and Last day (YYYY-MM-DD, valid until the end of that day in UTC, empty means no expiry).
- {save} checks the day and opens a question that shows the sudo command, whether the stack has a backup and a check set up and, for an update, that it commits and pushes to the source. {yes} grants, {no} or {enter} cancels.
- {back} discards the form and asks first when something changed.
- {grantremove} opens the list of the grants, and choosing one opens its question. {yes} withdraws it, and the user and every agent need sudo for this again. {no} or {enter} cancels.

Only users with access to qhost can hold a grant. Without such a user a message says so.
Granting the same action again replaces the expiry.
The Grants panel marks a grant as valid or says why it is not: expired, the stack is gone or the account changed.

Details: `qhost help grants`, `man qhost-grant-add`.
