---
title: Set up the deploy service
order: 9
keywords: [deploy service, setup, repair, rootless, system engine, root]
screens: [stacks/setup, detail/setup, runs/setup, containers/setup, proposals/setup, title:setup.title]
---
# Set up the deploy service

Until a deploy service is set up, the areas that need it show this note instead of their content. {setupdeploy} opens the setup dialog. In the Stacks area it is also offered on a host that has a service already, to add the one of a rootless engine.

- {yes} sets up the system engine, or confirms the last question. The last question lists the steps that run as root, and nothing runs before you answer.
- {rootless} chooses the rootless engine. {up} and {down} then pick a suggested user, and {next} completes it.
- {no} cancels. {enter} takes the marked answer.

Without root the setup asks for the sudo password before it runs.
If a set up service does not answer, the area shows the cause instead. {setupdeploy} repairs the deploy service of the system engine. A rootless instance that does not answer is named in the area and is not repaired here. Settings and System stay usable.
If the setup finds no step to repair, the note says so. The service log then names the reason: System, Log shows it, and the command line shows it with journalctl -u qhost-deploy.

Details: `qhost help deploy-setup`, `man qhost-deploy-service-setup`.
