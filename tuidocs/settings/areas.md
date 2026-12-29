---
title: Areas
order: 7
keywords: [areas, deployment, hide, show, deploy service]
screens: ["platform/areas", "title:title.areas"]
---
# Areas

This section says whether Deployment is shown: the main point Deployment with Stacks, Changes, Runs, Containers, Proposals and the pages of the deploy service instances.

- Choose shown or hidden, then {save} asks. {yes} confirms, {no} cancels. A change needs root and runs with sudo when you are not root.

Hiding only takes the screens out of the interface. A deploy service that is set up keeps running and keeps deploying on its schedule, and nothing is removed.
Showing Deployment on a host without a deploy service leads into its setup.
Without a choice, Deployment is shown once a deploy service or an instance for a rootless engine is set up. A file that cannot be used is shown as a problem and left as it is. The choice is then not offered.

Details: `qhost help areas`, `man qhost-area`.
