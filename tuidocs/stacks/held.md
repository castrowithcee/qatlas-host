---
title: Held back stacks
order: 2
keywords: [new stacks, held back, limit, decision, let in, raise limit]
screens: ["deployment/stacks/held", "title:title.held.admit"]
---
# Held back stacks

When a fetch brings more new stacks than a limit allows, none of them starts until you decide. This protects the host against a broken repository or a mistake. The stacks that were known before stay listed and run as usual, with their updates and monitoring.

Deployment > Stacks names them above its list, one entry per source with their number and the limit. A click on the entry or {held} opens this view, and so does the line of the Overview. It lists the stacks of one source and says for each whether it starts once it is let in or why it cannot: it is not readable, it has uncommitted changes, or another stack already has its name.

There are three ways to decide:

- Let stacks start once: {toggle} ticks the marked stack and {admit} lets the ticked ones in, {admitall} lets every one in. The limits stay as they are.
- Raise the limit: {edit} opens both limits of the deploy service. When the new limits leave room for all of them, they start with the next fetch.
- Leave them: {back} closes the view and changes nothing. They keep waiting. When they disappear from the repository, the entry ends by itself.

Before anything changes, a question says how many stacks start. {yes} runs it and {no} cancels. Without root it runs through sudo. When other stacks wait by the time you answer, nothing is let in and the new list shows, so that you can decide again.

- {search} filters the list. The tick at "all" then takes only the stacks shown, which helps with hundreds of them.
- {held} goes on to the next source where several hold stacks back. {reload} reads the list again.

Taking over projects, importing a stack and adding a stack folder may go over a limit, because you confirm them yourself. The question then names the limit.

Details: `qhost help sources`, `man qhost-stack-held`, `man qhost-stack-admit`.
