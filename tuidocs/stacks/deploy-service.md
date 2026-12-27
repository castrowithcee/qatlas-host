---
title: Set up the deploy service
order: 9
keywords: [deploy service, setup, repair, doctor, findings, not running, rootless, system engine, root]
screens: [deployment/stacks/setup, detail/setup, deployment/changes/setup, deployment/runs/setup, deployment/containers/setup, deployment/proposals/setup, title:setup.title]
---
# Set up the deploy service

Until a deploy service is set up, the pages that need it show this note instead of their content. The deploy service rolls out and updates your stacks. It runs as its own system user, apart from the host service, with access to Docker. {setupdeploy} opens the setup dialog. In Deployment > Stacks it is also offered on a host that has a service already, to add the one of a rootless engine.

- {yes} sets up the system engine, or confirms the last question. The last question lists the steps that run as root, and nothing runs before you answer.
- {rootless} chooses the rootless engine. {up} and {down} then pick a suggested user, and {next} completes it.
- {no} cancels. {enter} takes the marked answer.

Without root the setup asks for the sudo password before it runs.
If a set up service does not answer, the page shows the cause instead, and Host and Settings stay usable. {setupdeploy} then opens the findings of the doctor, filtered to the deploy service, with the cause and next step of each. A repair runs only after your Yes to its plan, and the view then shows the new state.
The command `:go doctor` opens the same findings on every page, unfiltered, a rootless instance that does not answer included. The service log names the reason too: Host > Log shows it, and the command line shows it with `journalctl -u qhost-deploy`.

Details: `qhost help deploy-setup`, `man qhost-deploy-service-setup`.
