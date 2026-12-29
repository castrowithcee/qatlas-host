---
title: Credentials
order: 2
keywords: [credentials, registry, login, token, github, instance]
screens: ["deployment/credentials", "title:title.cred"]
---
# Credentials

This page lists the stored credentials by name and storage time: registry logins and the GitHub token for changelogs. Their value is never shown again.

- {up} and {down} choose an entry.
- {new} opens the form Set a credential: Credential kind, then Registry host and Registry user for a registry login, and the hidden Token. {next} and {prev} move between the fields, {enter} opens the list of the kinds, {save} checks the form and asks, {back} discards it. A credential of the same name is replaced.
- {delete} asks to delete the chosen credential. {yes} deletes, {no} cancels.
- {instance} chooses the deploy service whose credentials the page shows.
- {reload} reads the list again.

{instance} appears only where several services exist. Without a default one, choose first, because the keys act on the instance shown.
A deleted credential cannot be recovered, and Qatlas Host then works anonymously for that service.

Details: `qhost help credentials`, `man qhost-credential`.
