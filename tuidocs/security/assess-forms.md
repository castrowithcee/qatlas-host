---
title: Assessment forms
order: 10
keywords: [accept, reason, fix, finding, assessment, port reason]
screens: ["title:title.asaccept", "title:title.asreason"]
---
# Assessment forms

Each form asks for one reason and leads to one question with the exact command after {save}. {back} discards the form.

## Accept a finding

You write why the finding stays as it is, for example "only reachable over the company VPN". The reason is required. Qatlas Host saves it with the finding in `/etc/qhost/security.json`, and nothing else on the host changes. The finding then counts for nothing and stays in the list as accepted, with your reason. The same acceptance holds for the same finding on later checks.

## Fix with a reason

A fix of a port without a reason needs the reason from you, because only you know why the port is open. The reason is saved with the port: as the comment of the ufw rule, or where Qatlas Host does not lead the firewall in `/etc/qhost/port-reasons.json`.
