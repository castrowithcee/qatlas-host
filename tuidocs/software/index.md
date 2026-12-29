---
title: Software
order: 12
keywords: [software, recipe, routes, reverse proxy, traefik, domain]
screens: [software]
---
# Software

The main point for the tools Qatlas Host sets up itself. It has two pages, below the main point in the sidebar:

- **Recipes:** the tools Qatlas Host can install and set up from a recipe, with their state on this host.
- **Routes:** which domain leads to which app through the reverse proxy, and the Traefik and Caddy labels and Caddy containers that stacks and the host carry already.

Everything here reads without sudo. Every change asks first with the exact commands and runs through `sudo qhost host apply`, so Host > Changes can undo it.

Details: `qhost help software-recipes`, `qhost help host-tui`.
