---
title: Replace the host key
order: 10
keywords: [host key, fingerprint, rekey, known hosts, git server]
screens: [title:title.rekey]
---
# Replace the host key

A git server that changed its SSH host key, for example after a move, is refused by Qatlas Host until the pinned key is replaced. {rekey} on a folder with a remote starts it.

- The first step reads the host key of the server and compares it with the pinned one. Nothing is stored.
- A sheet then shows the pinned and the presented fingerprint. Verify the presented one with the operator of the git platform before you go on.
- The form asks you to type the presented fingerprint. {save} checks it and asks the last question, {back} discards the form.
- Only the last question replaces the key. The old known_hosts file stays next to the new one as a backup.
- To undo it, replace the key again: the fingerprints swap their roles.

A key you did not expect can mean that someone intercepts the connection. Without root each step runs as `sudo qhost`, after a question that shows the command.

Details: `qhost help repository`
