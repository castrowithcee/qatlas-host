---
title: Add a remote
order: 5
keywords: [remote, push, compare, history]
screens: [title:title.remote]
---
# Add a remote

A local stack folder can run against a remote. The form asks for the address of the repository. The host key and the deploy key of the folder are checked as when you add a clone, and the folder is then compared with the repository before anything changes.

- {save} in the form takes the address. {back} discards it, after a question.
- {yes} answers the question about the comparison. {no} cancels, and {enter} takes the marked answer, which is cancel.
- {up} and {down} scroll the question.

The deploy key needs write access to the repository. Without a deploy key the key view opens instead and nothing changes.
The remote history is never overwritten. If secret-like files are in the commits to push, nothing is pushed and you remove the files from the history yourself.

Details: `qhost help sources`, `man qhost-source-remote`.
