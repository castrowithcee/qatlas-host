---
title: Open a blocked port
order: 14
keywords: [open port, blocked port, firewall, containers, reason]
screens: ["title:title.stackport"]
---
# Open a blocked port

The firewall also decides for the ports that containers publish. A port the stack publishes stays closed to the internet until the firewall lets it through, so the detail lists it under Ports the firewall blocks. Nothing is reachable from outside until you open it. A port that the compose files bind to a loopback address is not listed, as it is not reachable from outside anyway.

- {next} and {prev} move between the fields.
- Port: one of the blocked ports of the stack, always tcp.
- Reason: required, one line, stored with the rule so that anyone who reads the firewall later sees why the port is open.
- {save} checks the reason and opens a question with the exact commands. {yes} runs them with sudo, and the rule lets everyone on the internet reach the port. {no} or {enter} cancels.
- {back} discards the form.

The change goes into the journal and can be undone. The list disappears once the port is open.

Details: `qhost help host-admin`.
