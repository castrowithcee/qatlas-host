---
title: Setup from a file
order: 15
keywords: [setup file, profile, first setup, paste, password, sudo qhost setup --file, open points]
screens: ["title:title.fsfile", "title:title.fsfilepassword"]
---
# Setup from a file

Instead of answering each step of the first setup, paste a setup file with {fsfile} on the page First setup, or start `sudo qhost setup --file <file>`. Write the file beforehand on your own computer: `qhost profile template` prints one to fill in, `qhost help profiles` describes it.

Qatlas Host checks the file against the host and shows one overview: per entry whether it runs, is done already, does not fit (with the reason), is not part of the setup (with the place to do it) or is skipped, then every change in its order with its exact commands. Nothing runs before you confirm. One confirmation runs all changes this login can run, one after another, as actions of `qhost host apply`. If one fails, the rest stops and the page shows the host as it is.

- **Password:** a password in the file is set for the new administrator and never stored; the overview reminds you that it stands in plain text in your local file. Without one, Qatlas Host asks for it; leave both fields empty and it makes a random one, which the overview shows once.
- **New logins:** the test of the administrator, a new SSH port and the firewall each need a new login. The run stops there and the page says what to do. In the new login the port or the firewall is confirmed as usual; then give the file again with `--file` or paste it. Each time the file is checked and shown again and needs its own confirmation.
- **What stays open:** afterwards the page lists what the file left open, with the place in Qatlas Host to do it.

The file is read into memory only, never written anywhere, and overwritten once it is checked.
