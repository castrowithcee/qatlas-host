---
title: Set up the deploy service
order: 9
keywords: [deploy service, setup, repair, doctor, findings, not running, rootless, system engine, root]
screens: [deployment/stacks/setup, detail/setup, deployment/runs/setup, deployment/containers/setup, deployment/proposals/setup, title:setup.title]
---
# Set up the deploy service

Until a deploy service is set up, the areas that need it show this note instead of their content. {setupdeploy} opens the setup dialog. In the Stacks area it is also offered on a host that has a service already, to add the one of a rootless engine.

- {yes} sets up the system engine, or confirms the last question. The last question lists the steps that run as root, and nothing runs before you answer.
- {rootless} chooses the rootless engine. {up} and {down} then pick a suggested user, and {next} completes it.
- {no} cancels. {enter} takes the marked answer.

Without root the setup asks for the sudo password before it runs.
If a set up service does not answer, the area shows the cause instead, and Settings and System stay usable. {setupdeploy} then opens the findings of the doctor, filtered to the deploy service, with the cause and next step of each. A repair runs only after your Yes to its plan, and the view then shows the new state.
The command `:go doctor` opens the same findings in every area, unfiltered, a rootless instance that does not answer included. The service log names the reason too: System, Log shows it, and the command line shows it with journalctl -u qhost-deploy.

Details: `qhost help deploy-setup`, `man qhost-deploy-service-setup`.
