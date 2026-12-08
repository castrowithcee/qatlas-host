---
title: Update qhost
order: 14
keywords: [update, qhost, version, release, install, restart, sudo]
screens: [title:title.selfupdate]
---
# Update qhost

{update} on any page updates qhost itself. It first asks the release server whether a newer release exists, without root and without changing anything. Without a newer release the message line says so.

- With a newer release a question names both versions and the exact command, qhost update --confirm --yes --output json, through sudo, or as root without it. The question says that a release is downloaded from GitHub and that the deploy service restarts.
- {yes} installs it, {no} and {enter} cancel.
- Afterwards the interface names the new version and that it has to be started again. It keeps running the old version until then and does not restart itself. {yes} quits, {no} closes the message. The connection to the deploy service may break for a moment while it restarts.

The update of the marked stacks is on {stackupdate}.
