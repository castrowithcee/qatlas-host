---
title: Take over versions
order: 10
keywords: [promote, take over, versions, source stack, images]
screens: ["title:title.promotepick", "title:title.promote"]
---
# Take over versions

{promote} sets the image versions of this stack to those another stack runs. It opens a list of the other stacks of the host, with the promote source of the update rules marked first when one is set. Choosing a stack reads it and asks the service for a preview.

- {yes} runs the promotion. A failing run is rolled back.
- {no} or {enter} cancels and changes nothing.
- In the list, {enter} chooses, {back} leaves it without a change.

If this stack already has the versions for the images they share, a message says there is nothing to take over. Otherwise a question shows the source stack and its commit, whether the source is still under observation, whether the image fingerprints are compared, and each variable with its old and new version.
The service refuses when the source deployed another commit since the preview.

Details: `qhost help promote`, `man qhost-stack-promote`.
