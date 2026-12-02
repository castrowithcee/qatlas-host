---
title: Move a project into a source
order: 3
keywords: [move, preview, source, blocks, warnings, rollback]
screens: ["title:move.title"]
---
# Move a project into a source

This moves a foreign project into an existing source, chosen in the adopt form. The preview shows the folder, the target, the files of the first commit, blocks and warnings, and changes nothing.

- {yes} moves the project. The last question shows the command, which runs through sudo or directly as root.
- {no} cancels, {up} and {down} scroll.

A block means the move cannot be done as it is, and the sheet then only closes with {no}, {enter} or {back}.
A warning such as downtime is shown but does not stop the move.

Details: `qhost help sources`, `man qhost-source-move`.
