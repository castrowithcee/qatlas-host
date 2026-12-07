---
title: Updates
order: 13
keywords: [updates, security, packages, apt, restart, held back]
screens: [system/updates]
---
# Updates

The page shows the software updates this host offers: each package with the version installed and the new one. Security updates come first and are marked. A package the package manager holds back is listed last as held back, with the reason, because it cannot be installed yet.

- {up} and {down} mark a package, {search} filters the list. {back} clears the filter.
- {reload} reads the updates again.

Above the list stands when the list of packages was refreshed. It only knows updates up to that time.
If the host needs a restart for software that is already installed, the page says so. It only tells you; nothing is installed or restarted from here.
On a system without apt the page says that updates are not supported there yet.

Details: `qhost help host-tui`, `qhost help host-admin`.
