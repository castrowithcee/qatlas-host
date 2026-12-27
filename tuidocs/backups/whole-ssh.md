---
title: "14. SSH keys and settings of the server"
order: 34
keywords: [ssh, host keys, fingerprint, confirm, time limit]
screens: [backups/whole/ssh]
---
# 14. SSH keys and settings of the server

Takes the SSH keys of the old server over, so that computers that know it do not warn. That is safe only when the old server is off for good and nobody else ever had access to it. Otherwise untick them. Computers that already know the present key of this server warn once.

Of the settings only harmless ones come. The hardening and the port of this server stay.

The change has a time limit of 10 minutes. Leave this session open, log in again over SSH from a second terminal, start Qatlas Host there, open this page and confirm with {enter}. Without that the present keys and settings come back by themselves. After it the replaced keys are deleted.

Same on the command line: `sudo qhost backup restore-ssh`, then `sudo qhost host confirm`.
