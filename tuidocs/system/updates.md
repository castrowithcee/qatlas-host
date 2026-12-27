---
title: Updates
order: 13
keywords: [updates, security, packages, apt, restart, held back, automatic updates, unattended-upgrades, dnf-automatic]
screens: [host/updates, "title:title.autoupdates", "title:title.rebootpackages"]
---
# Updates

The page shows the software updates this host offers: each package with the version installed and the new one. Security updates come first and are marked. A package the package manager holds back is listed last as held back, with the reason, because it cannot be installed yet.

- {up} and {down} mark a package, {search} filters the list. {back} clears the filter.
- {updatesrefresh} refreshes the list of packages: the package manager asks its sources which updates exist. Nothing is installed.
- {updatesinstall} installs all updates, {updatessecurity} only the security updates. Packages held back are never installed.
- {edit} sets up the automatic updates or takes over those the system already runs.
- {rebootlist} lists the packages that ask for a restart, one per line, packages of one family such as the kernel images together.
- {reload} reads the updates again.

Every action asks first. The question names the packages and what follows: installing takes minutes, the previous versions are not kept, so it cannot be undone, and programs that are updated may restart. {yes} hands the terminal to `sudo qhost host apply`, which shows the output of the package manager while it runs. If another update is running, it waits up to 10 minutes for it to finish. Afterwards the page reads again. Every run is written to the action log of the host service.

Above the list stands when the list of packages was refreshed. It only knows updates up to that time. From an age of 7 days on, or while the list was never loaded, a card offers the refresh.
If the host needs a restart for software that is already installed, a card says for how many packages and offers the restart, and the Overview shows the same hint. Until the restart, the old versions keep running. Qatlas Host restarts the host by itself only when the automatic updates are set up to do so.
- {hostreboot} restarts the host. It asks first and shows the exact command; every service and every stack stops while the host restarts and starts again when it is up, and everyone logged in is disconnected. The restart begins one minute after you confirm, so that the change is recorded first, and cannot be undone. {yes} runs it with sudo, {no} drops it. The channels of the host get the message reboot-required once for each time the host needs a restart.
One line above the list says what was found: set up by Qatlas Host (with the days and the time they start), running already without Qatlas Host, not set up, or not running. If those Qatlas Host set up do not run, or their setting or the schedule cannot be read, a card says so. The system's service is unattended-upgrades on Debian and Ubuntu and dnf-automatic on RHEL, Rocky Linux and AlmaLinux.
{edit} opens a form. It starts with what was found in full, the place "Updates of the host" of the schedule and what the system had set before. Then: install all updates or only security updates, and restart the host by itself or not. The restart is off at first, because it stops every service and stack, and a late run can hit the window of the deployment. A question names the files Qatlas Host writes, says that files of the system stay as they are and that a missing package is installed, and runs only after you confirm. The Changes page undoes the setup.
On a system without apt or dnf the page says that updates are not supported there yet.

Details: `qhost help host-tui`, `qhost help host-admin`.
