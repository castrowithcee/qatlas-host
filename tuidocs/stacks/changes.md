---
title: Uncommitted changes
order: 10
keywords: [changes, diff, uncommitted, commit, discard, modified, new, deleted]
screens: [stacks/changes, title:title.diff]
---
# Uncommitted changes

The view lists the files of a stack folder that differ from its last commit, each marked modified, new or deleted, with its stack, empty for a file outside the stacks.

- {enter} shows the diff of the marked file. Without root it is read through sudo after a question. Nothing changes.
- {delete} discards the change of the marked file, after a question.
- {commit} commits all files of the list, after a question.
- {search} filters the list. {up} and {down} choose a file.
- {back} leaves the view. {reload} reads the list again.

In the diff:

- {up}, {down}, {pageup} and {pagedown} scroll.
- {search} searches the diff. {log.next} and {log.prev} jump between matches.
- {log.wrap} wraps long lines. {text.numbers} shows line numbers.
- {back} returns to the list. In the question about the diff, {yes} reads it and {no} cancels.

A list that is cut cannot be committed here.

Details: `qhost help sources`, `man qhost-source-changes`.
