---
title: Set the deploy key
order: 8
keywords: [deploy key, store, generate, private key, key file]
screens: [title:title.key]
---
# Set the deploy key

The form stores an existing deploy key or lets the service generate a new one. Its fields are visible at once, and the focus starts on the tab line.

- {down} or a click moves into the form, {edit} too. {up} on the first field leads back to the tab line, after a question if there are unsaved changes.
- {left} and {right} step through the choices, {enter} opens the list. In the key field {enter} starts a new line.
- {next} and {prev} move between the fields.
- {save} takes the form. {back} discards it, after a question.
- {yes} does it. Without root it asks for the sudo password first. {no} cancels, and {enter} takes the marked answer, which is cancel.

Replacing a key cannot be undone: the old key stops working at once and the git platform refuses this host until the new public key is entered there.
Storing takes the OpenSSH private key without passphrase either pasted or from a key file, not both. Saving asks for confirmation, with the old fingerprint and the new key, and a save that changes nothing is refused.
The key is never shown. Afterwards the page shows the public part. The same dialog tells you when a folder you wanted to add has no deploy key yet.

Details: `qhost help credentials`, `man qhost-key-set`.
