---
title: Areas
order: 7
keywords: [areas, deployment, hide, show, deploy service]
screens: ["platform/areas", "title:title.areas"]
---
# Areas

This page shows whether Deployment is shown: the main point Deployment with Stacks, Changes, Runs, Containers, Proposals and the pages of the deploy service instances.

- {edit} asks to hide Deployment, or to show it again when it is hidden. {yes} confirms, {no} cancels. A change needs root, so a further question follows when you are not root.
- {reload} reads the choice again.

Hiding only takes the screens out of the interface. A deploy service that is set up keeps running and keeps deploying on its schedule, and nothing is removed.
Showing Deployment on a host without a deploy service leads into its setup.
Without a choice, Deployment is shown once a deploy service or an instance for a rootless engine is set up. A file that cannot be used is shown as a problem and left as it is. {edit} is then not offered.

Details: `qhost help areas`, `man qhost-area`.
