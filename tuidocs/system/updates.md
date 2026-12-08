---
title: Updates
order: 13
keywords: [updates, security, packages, apt, restart, held back, automatic updates, unattended-upgrades]
screens: [system/updates, "title:title.autoupdates"]
---
# Updates

The page shows the software updates this host offers: each package with the version installed and the new one. Security updates come first and are marked. A package the package manager holds back is listed last as held back, with the reason, because it cannot be installed yet.

- {up} and {down} mark a package, {search} filters the list. {back} clears the filter.
- {edit} sets up the automatic updates or takes over those the system already runs. {reload} reads the updates again.

Above the list stands when the list of packages was refreshed. It only knows updates up to that time.
If the host needs a restart for software that is already installed, the page says so. It only tells you; updates are not installed or restarted from here.
The block Automatic updates above shows what was found: set up by qhost, running already without qhost (with what was set before), not set up, or switched off. It also shows when they start, which is the place "Updates of the host" of the schedule, after the backup and the deployment.
{edit} opens a form: install all updates or only security updates, and restart the host by itself or not. The restart is off at first, because it stops every service and stack, and a late run can hit the window of the deployment. A question names the files qhost writes, says that files of the system stay as they are and that a missing package is installed, and runs only after you confirm. The Changes page undoes the setup.
On a system without apt the page says that updates are not supported there yet.

Details: `qhost help host-tui`, `qhost help host-admin`.
