---
title: Network of a stack
order: 13
keywords: [network, proxy, join, reverse proxy, compose file, rollout]
screens: ["title:title.netjoin", "title:title.netleave", "title:title.netadopt", "title:title.netjoined"]
---
# Network of a stack

A stack can join its services to a network of its own, shared with the reverse proxy and with no other stack. The Network panel of the stack detail shows where the join is held: not at all, in the file of Qatlas Host, or in the compose file of the stack. For a file it also shows the services, the path and the lines that keep the join in the compose file instead. A service of the file that is gone or cannot join any more shows its reason as a problem, and its join does nothing then, while the others still join. Warnings of the check and of the doctor about the network stand with the other findings of the stack.

- {netjoin} opens the list of the services of the stack, and choosing one opens its question. A service that cannot join, for example with network mode host, is listed with its reason and refused when chosen. {yes} joins it, {no} or {enter} cancels. The joins of other services stay, so several services can answer for their own domains.
- {netleave} asks first, and where several services join, a list asks which one or all. {yes} ends every join at once: the running containers are disconnected from the network and the network is removed. For one service only that join ends at the next rollout, and the network stays for the others. The question names the routes that stop answering. The result shows the lines for the compose file and any container that keeps the network, with the reason.
- {netadopt} keeps the join of the compose file as the file of Qatlas Host too. Where several services join, a list asks which. The compose file is not changed.

A join takes effect at the next rollout of the stack, and a question then offers to roll the stack out now, with {yes}. The keys appear only where they act: {netjoin} without a join or with a file, {netleave} with a file, {netadopt} with a join of the compose file.

Details: `qhost help stack-network`.
