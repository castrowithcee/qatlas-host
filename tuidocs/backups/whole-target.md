---
title: "1. Connect the backup target with its key"
order: 21
keywords: [connect target, repository, key]
screens: [backups/whole/target]
---
# 1. Connect the backup target with its key

{enter} asks for the name and kind of the target, how to reach it and the key of its backups. The form is set to a repository that exists. Qatlas Host opens it with the key, keeps the key encrypted on this host and changes nothing in the repository. A wrong key sets nothing up.

You need the key you saved when the old server made its backups. Without it nobody can read them, Qatlas Host included.

Then Qatlas Host reads the snapshots and goes on with the next step. Same on the command line: `sudo qhost backup target add` with `--existing`.
