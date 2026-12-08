---
title: Welcome
order: 1
keywords: [areas, help, search]
---
# Welcome

The interface has one area for each job: Overview, Stacks, Runs, Settings, Containers, Proposals and System.

- {left} and {right} on the tab line switch between the areas. {command} and the name of an area opens it. Every command is either `go`, which only opens something such as an area, a sub-tab or a view, or `do`, which triggers or switches something. The prefix is optional when you type: `go ` or `do ` before the text limits the list to that kind, and the bare name finds as before. In Settings and System, `go` also opens a sub-tab, such as `go settings credentials`.
- The detail of a stack is a view, not an area: {enter} opens it in Stacks, {stackdetail} in Containers and Runs.
- {help} or {help.f9} opens the help of the screen. Back closes it and returns to the screen you left.
- {help.outline} opens the overview and {search} the search.
- {menu} opens the menu with all areas and their pages in every navigation form.

The header shows the running version of qhost at the top right. When a newer stable release exists, "<version> available" stands beside it, and a click on it starts the self-update like {update}. The interface looks for it at start and then at most once a day, in the background and without a message when it fails, has no network or is a development build. Turn the check off in Settings > General or with the environment variable `QHOST_NO_UPDATE_CHECK=1`, which wins.

{keys} or {keys.f4} opens the action overview. Under This screen it explains the keys of the screen in a sentence each, under Everywhere the keys that act on every screen. {help.f9} and {keys.f4} also work inside a text field, where the question mark and the letter are typed as characters.
