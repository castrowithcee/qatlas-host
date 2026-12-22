---
title: "11. Deploy services and sources"
order: 31
keywords: [deploy service, git, sources, rootless]
screens: [backups/whole/deploy]
---
# 11. Deploy services and sources

Sets up the deploy service of each Docker engine and binds the Git folders of its stacks. Every stack is stopped at first, so nothing starts with empty folders before its data is back.

Same on the command line: `sudo qhost backup restore-deploy`.
