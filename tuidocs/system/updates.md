---
title: Updates
order: 13
keywords: [updates, security, packages, apt, restart, held back]
screens: [system/updates]
---
# Updates

The page shows the software updates this host offers: each package with the version installed and the new one. Security updates come first and are marked. A package the package manager holds back is listed last as held back, with the reason, because it cannot be installed yet.

- {up} and {down} mark a package, {search} filters the list. {back} clears the filter.
- {updatesrefresh} refreshes the list of packages: the package manager asks its sources which updates exist. Nothing is installed.
- {updatesinstall} installs all updates, {updatessecurity} only the security updates. Packages held back are never installed.
- {reload} reads the updates again.

Every action asks first. The question names the packages and what follows: installing takes minutes, the previous versions are not kept, so it cannot be undone, and programs that are updated may restart. {yes} hands the terminal to `sudo qhost host apply`, which shows the output of the package manager while it runs. If another update is running, it waits up to 10 minutes for it to finish. Afterwards the page reads again. Every run is written to the action log of the host service.

Above the list stands when the list of packages was refreshed. It only knows updates up to that time.
If the host needs a restart for software that is already installed, the page says so and names the packages that ask for it, and the Overview shows the same hint. Until the restart, the old versions keep running. qhost never restarts the host by itself.
- {hostreboot} restarts the host. It asks first and shows the exact command; every service and every stack stops while the host restarts and starts again when it is up, and everyone logged in is disconnected. The restart begins one minute after you confirm, so that the change is recorded first, and cannot be undone. {yes} runs it with sudo, {no} drops it. The channels of the host get the message reboot-required once for each time the host needs a restart.
On a system without apt the page says that updates are not supported there yet.

Details: `qhost help host-tui`, `qhost help host-admin`.
