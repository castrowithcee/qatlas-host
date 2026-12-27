---
title: "6. Software recipes and Docker"
order: 26
keywords: [recipes, docker, daemon.json, tools]
screens: [backups/whole/recipes]
---
# 6. Software recipes and Docker

Installs the software Qatlas Host had set up on the old server with its recipes, Docker first. The settings of Docker come only before the first container runs here, because they can move the data of Docker. Secrets of a recipe are not in the backup, the page names where you add them again.

Same on the command line: `sudo qhost backup restore-recipes`.
