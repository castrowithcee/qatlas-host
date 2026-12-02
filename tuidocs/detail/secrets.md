---
title: Secrets of a stack
order: 8
keywords: [secrets, set, delete, value, name]
screens: ["title:title.secret", "title:title.secretdelete"]
---
# Secrets of a stack

{new} opens a form for one secret. {delete} opens the list of the secret names of the stack, and choosing one opens its question. The Secrets panel lists only names. A value is never shown again.

- {next} and {prev} move between Name and Value.
- Name: a secret of that name is replaced. Value: hidden while typed.
- {save} checks both and opens a question. {yes} lets the service store the value in the secrets file of the stack. {no} or {enter} cancels.
- {back} discards the form and asks first when something changed.
- In the question to delete a secret, {yes} deletes it, and its value cannot be recovered. {no} or {enter} cancels.

Both changes apply from the next deployment.
A stack without secrets gets a message instead of the list.

Details: `man qhost-stack-secret-set`, `man qhost-stack-secret-delete`.
