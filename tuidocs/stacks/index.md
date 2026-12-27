---
title: Stacks
order: 3
keywords: [stacks, stack folders, git, clone, deploy key, deploy service]
screens: [deployment]
---
# Stacks

Deployment > Stacks lists the stacks of the host under the stack folders they live in. A stack folder is a folder with Compose files that Qatlas Host deploys from, either a clone of a git repository or a local repository.

- The list shows each folder with its stacks and lets you add, fetch and release folders.
- Adding a folder is a short series of questions. Nothing changes before the last one.
- {stackimport} sets up a stack from the archive of an export on another host, after a preview. It works on an empty page too.
- A folder with a remote needs a deploy key that you enter on the git platform.
- The deploy service rolls the stacks out. It must be set up before the page has content.
