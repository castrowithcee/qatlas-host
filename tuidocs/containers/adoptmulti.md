---
title: Adopt several projects
order: 4
keywords: [adopt, several, table, tick, move, foreign projects, source, downtime, rollback]
screens: [deployment/containers/adoptmulti, "title:multi.title"]
---
# Adopt several projects

{adoptmulti} on the Containers list asks for a source, then shows every foreign project in a table with its folder, engine, running containers and state. The state is one of:

- movable: the move into this source can run.
- movable, downtime: the project runs and goes down while it moves.
- not possible, with the reason and what to change: a block of the preview, another engine or file system than the source, a folder name that another project would share, or a project whose engine has no deploy service.

A project that cannot move stays in the table and cannot be ticked.

- {toggle} ticks or unticks the marked project, {adoptall} ticks every project that can move.
- {enter} opens the preview of the marked project, as the single adoption shows it, and moves that one alone after {yes}.
- {adoptrun} asks once about all ticked projects: each with target, downtime and left-out files, and the command when you are not root. It needs one sudo password.
- {back} leaves the table.

The projects move one after the other. The preview is taken again before each one, and a project that is blocked by then is skipped. A project that fails is taken back completely and the next one follows. A way back that does not finish stops the rest: the result then lists what is left to do by hand.
The result names every project as moved, taken back, skipped or not attempted. Data is never copied or deleted.

Details: `qhost help sources`, `man qhost-source-move`.
