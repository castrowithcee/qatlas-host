---
title: Adopt a foreign project
order: 2
keywords: [adopt, take over, foreign project, own source, git repository, move, stack folder]
screens: ["title:title.adopt"]
---
# Adopt a foreign project

Adopting turns a running Compose project into a stack folder of this host, starting from the labels of its containers. Nothing changes before the last question.

A form first asks how:

- A source of its own makes the folder a stack folder of its own, with a new Git repository where it has none.
- Moved into the source gives the project a folder inside an existing source, see the page on the move.
- {enter} opens the choice, {save} continues, {back} discards the form. When no source of the engine can take the project, the form says why and where to create one (Stacks > Add a stack folder); a source of its own stays the choice.

The next sheets are the questions of adding a stack folder:

- {yes} makes the changes, {no} or {enter} cancels, {up} and {down} scroll.
- {withremote} and {choose} may be offered, as there.

A folder that became a source of its own can no longer move into an existing source.
Warnings name what a deploy would pass to Compose differently from what runs now, so the first deploy would create new containers instead of taking over the running ones.
A project that cannot be taken over gets a sheet with the reason and no way on. Close it with {no}, {enter} or {back}.

Details: `qhost help sources`, `man qhost-source-add`.
