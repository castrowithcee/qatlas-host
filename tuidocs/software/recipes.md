---
title: Recipes
order: 13
keywords: [software, recipe, install, take over, correction, settings, remove, package, vault, secret]
screens: ["software/software", "title:title.recipe", "title:title.collection"]
---
# Recipes

The page for the tools Qatlas Host can install and set up from a recipe. A recipe is part of Qatlas Host itself and only uses fixed steps: install packages, write files from a template, start a service, check the result. It never runs a script.

The list shows every recipe of this version with its state on this host, read without sudo from the package database and from `/etc/qhost/recipes.json`:

- missing: none of its packages is installed.
- present: it is installed, but not by Qatlas Host. Qatlas Host leaves it alone until you take it over.
- partly present: some of its packages are there, for example a library other tools share.
- installed: Qatlas Host installed it and leads it. taken over: it was there before and Qatlas Host leads it now.
- correction ready: Qatlas Host leads it, and this version of Qatlas Host corrects something in what an older one set up. check as root: only root can tell, because only root may read a file that shows it.

{enter} opens the view of a recipe: its packages, the installed versions, the files and services it touches and its settings. A secret setting is never shown. A view longer than the screen scrolls with {up}, {down}, {pageup}, {pagedown}, {first} and {last} and with the mouse wheel, and the footer shows the position.

- {recipeinstall} installs the tool, {recipetakeover} hands a tool that is present to Qatlas Host, {edit} changes its settings and {delete} removes it. Install, take over and settings open the form of the settings first.
- A tool that comes from its own signed release, such as Qatlas Argus, is a program and no package. Its view names the repository, the user and the path of the program. Install and take over offer the users of the host, and the first entry stands for the administrator who confirms. It has no settings to change: to have it for another user, remove it and install it again. It updates itself.
- {recipecorrect} applies a correction. The view of the recipe names what it changes and which services or stack restart, and the question names it again. The stored settings stay, so none is asked for. An update of Qatlas Host never applies a correction by itself, and if Host > Changes undoes it, it is offered again.
- Every action asks with the exact commands. {yes} hands the terminal to `sudo qhost host apply`, so the change is a journal entry that Host > Changes can undo. With a secret setting it runs `sudo qhost software <verb> --secrets-stdin` instead: the secret goes on standard input to the vault of the host service, never into a command.
- A file of a recipe changed by hand is never overwritten or removed silently: the change shows the difference and asks whether to replace it.
- Removing removes only the packages Qatlas Host installed. Configuration files stay, and a taken-over tool keeps everything.
- Traefik and Caddy are two reverse proxies that need the same ports 80 and 443, so only one can be installed. To change from one to the other and keep all routes, run `sudo qhost software switch caddy` (or `traefik`) in a terminal: it stops the old proxy, starts the new one with a file for every route and keeps your apps' networks. Domains are not served for a few seconds while it starts. Installing the second one here is refused with this hint.
- Traefik also reads the Traefik labels in your compose files, unless you turn off **Read stack labels** in its settings. A new Traefik has it on, one from an earlier version off until you turn it on. After a change, each stack that runs already needs a rollout to take part.
- Web host is a collection: it sets up Docker, a reverse proxy of your choice (Traefik or Caddy) and fail2ban in this order. It stands in the list among the recipes; {enter} opens it and shows what would happen to each tool, and {recipeinstall} asks for the proxy and its settings. A tool that is already there is taken over, not replaced, and one that Qatlas Host leads stays as it is. Each tool is its own change with its own journal entry: if one stops, the ones before it stay and the report names the one that stopped. After your confirmation {yes} hands the terminal to `sudo qhost software install web-host proxy=<your choice> --confirm`; you can run it yourself without `--confirm`, and it then shows what it would do and asks first.
- {reload} reads the list again.

Details: `qhost help software-recipes`.
