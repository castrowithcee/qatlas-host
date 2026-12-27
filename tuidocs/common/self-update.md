---
title: Update Qatlas Host
order: 14
keywords: [update, qhost, version, release, install, restart, sudo]
screens: [title:title.selfupdate, title:title.releasehint]
---
# Update Qatlas Host

{update} on any page updates Qatlas Host itself. It first asks the release server whether a newer release exists, without root and without changing anything. Without a newer release a notice says so.

- With a newer release a question names both versions and the exact command, `qhost update --confirm --yes --output json`, through sudo, or as root without it. The question says that a release is downloaded from GitHub and that the deploy service restarts.
- {yes} installs it, {no} and {enter} cancel.
- Afterwards the interface names the new version and that it has to be started again. It keeps running the old version until then and does not restart itself. {yes} quits, {no} closes the message. The connection to the deploy service may break for a moment while it restarts.

## Before an installation

Fixes to recipes come with a release only. When a newer stable release is out, installing or taking over a recipe, installing a collection and a setup from a file or profile with recipes ask first, after you confirmed the change.

- {yes} updates Qatlas Host first, as above. Restart the interface afterwards and install then.
- {installanyway} goes on with the installation as it was confirmed.
- {no} and {enter} cancel it.

Without network, on an error and with the check for new releases switched off (Settings > General or `QHOST_NO_UPDATE_CHECK=1`), nothing is asked.

The update of the marked stacks is on {stackupdate}.
