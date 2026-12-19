---
title: Changes of a folder
order: 10
keywords: [changes, diff, uncommitted, commit, discard, modified, new, deleted]
screens: [deployment/stacks/changes, title:title.diff]
---
# Changes of a folder

The view lists the files of a stack folder that differ from its last commit, each marked modified, new, deleted or, in an open conflict, ! conflict, with its stack, empty for a file outside the stacks.

- {enter} shows the diff of the marked file. Without root it is read through sudo after a question. Nothing changes.
- {delete} discards the change of the marked file, after a question.
- {commit} commits all files of the list, after a question.
- {abortconflict} aborts an open merge or other conflict of the folder, after a question. It is offered only then.
- {takemine}, {taketheirs}, {edit} and {commitmerge} settle an open merge and commit it, see "Resolve a merge conflict". They are offered only then.
- {search} filters the list. {up} and {down} choose a file.
- {back} leaves the view. {reload} reads the list again.

In the diff:

- {up}, {down}, {pageup} and {pagedown} scroll.
- {search} searches the diff. {log.next} and {log.prev} jump between matches.
- {log.wrap} wraps long lines. {text.numbers} shows line numbers.
- {back} returns to the list. In the question about the diff, {yes} reads it and {no} cancels.

A list that is cut cannot be committed here.

The view opens with {changes} from a folder row, from the file browser of the folder and from a row of Deployment > Changes, where {back} leads back to. {commit} on a folder row or in the file browser opens it and asks the commit of all files. To commit single stacks, use Deployment > Changes, see "Commit stack by stack".

Details: `qhost help sources`, `man qhost-source-changes`.
