---
title: Firewall forms
order: 13
keywords: [open port, close port, reason, port reason, ufw, firewall]
screens: ["title:title.fwopen", "title:title.fwclose", "title:title.fwreason"]
---
# Firewall forms

Each form leads to one question with the exact command after {save}. {back} discards the form, {next} and {prev} move between the fields.

## Open a port

Enter the port (1 to 65535), choose tcp or udp, and give a reason: one line, at most 120 characters, not starting with a dash. The reason is required. ufw stores it as the comment of the rule. Opening lets everyone on the internet reach whatever listens on the port.

## Close a port

Choose one of the ports the firewall lets through, also one that nothing listens on. Qatlas Host deletes the ufw rule that opens it. The port of the SSH server is never closed.

## Port reason

Only where Qatlas Host does not lead the firewall. Choose a port the page lists and give a reason: one line, at most 120 characters, not starting with a dash. The reason is required. This kind of firewall has no note on a rule, so Qatlas Host saves the reason in its own file, `/etc/qhost/port-reasons.json`, and changes nothing in the firewall. Saving again for the same port replaces the reason.

Undo on Host > Changes reverses either change.
