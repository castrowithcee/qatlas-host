---
title: "Restore a host"
order: 20
keywords: [restore a host, whole host, lost server, new server, guided, steps, progress, continue, disaster]
screens: [backups/whole, title:title.gdrun, title:title.gddiscard]
---
# Restore a host

The third page of Backups brings everything that fits from an old server back onto this one, in 18 steps from its backup. It lists the steps with their state and result, and the mark stands on the step to go on with. {enter} opens it. Each step has a help page of its own.

- **Nothing is locked.** Leave a step out with {skip} and open it later at any time. A step that failed holds back no other: {guidenext} goes on.
- **Before a step runs** its page lists every entry with what to know. {toggle} ticks one. What is here already and what is never taken over stands below, with the reason of the marked entry at the end of the page. {enter} asks with the exact command, then sudo runs it.
- **After it ran** the page shows what became of each entry. Ticked entries that did not come back stand first. {guideagain} reads the entries again and does the step once more. Nothing is done twice.
- **You can stop at any time**, also by closing the terminal. The progress lies on the server, readable by root only, without any key or passphrase. After an abort, a restart or a new login the page stands at the same step. A step that was cut off is open again and shows what is left.
- A change of a step that did not finish cannot be confirmed. The page shows when the host takes it back and that Host > Changes lets you do it earlier.
- While a step is open, the overview offers to go on: the interface starts there with that line marked, and {enter} leads to the step.
- {delete} discards the progress, for example to restore from another snapshot. What is restored stays.

Reading the state needs root, so the page waits for {enter} and sudo may ask for your password.

Same on the command line: `sudo qhost backup restore-host`. `qhost backup restore-host --help` lists the whole way.
