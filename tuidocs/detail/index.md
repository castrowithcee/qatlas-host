---
title: Stack detail
order: 4
keywords: [stack detail, versions, backups, secrets, webhooks, grants, update rules]
screens: [detail]
---
# Stack detail

The detail is the view of one stack and stands under Deployment > Stacks, whichever page you opened it from. It shows the stack you chose in Stacks with {enter}, or in Containers and Runs with {stackdetail}: its mode, state and findings, then one panel each for Image versions, Containers, Network, Changelog, Major, Secrets, Webhooks, Grants, Backups, Resource use, Size, Last runs and Functions. Cards at the top show, while they apply, a stopped stack, containers stopped or removed outside Qatlas Host with the time ({stackstart} in Stacks brings them back), missing data directories, blocked ports, a failure, a halted repair and what the page could not read. {notescollapse} and {notesexpand} leave the cards as they are. A repair, an observation and skipped versions also stand in the facts below the title. The line Last window gives the result of the last maintenance window for the stack, with its time, the reason of a skip and the windows skipped in a row; it is absent until a window gave the stack a result.

- {up}, {down}, {pageup}, {pagedown}, {first} and {last} scroll, and {up} at the top leads to the sidebar. {reload} reads everything again. {back} returns to where you opened it from.
- The Changelog and Major panels hold one section per version, with its whole text. The newest version of each component is open, the older ones are folded. {up} and {down} also move between the title lines, {enter} or a click on a title folds or unfolds one, {notescollapse} folds all and {notesexpand} unfolds all. Qatlas Host keeps what you folded until you quit.

The sections of the third level hold the pages Overview, Update rules, Backup, Compose and Check. Overview is the view described here. Each other page is the form of that part of the settings: its fields show at once, and {next}, {enter} or a click leads into it. The sidebar shows these sections below the stack, where you choose them. {edit}, {backupform}, {composeform} and {checkform} open their page with the focus in the form. A change of page with unsaved changes asks first.

On the overview these keys open a form, a list or a question. Nothing changes before its answer:

- {updatemajor} updates once to the newest version beyond the rules. It works only while such a version is known. The ceiling stays.
- {removesettings} removes all settings of the stack.
- {datadirs} creates the missing data directories. It works only while its card shows.
- {openport} opens a port of the stack that the firewall blocks, after a reason and a question. It works only while the card about blocked ports shows.
- {new} sets a secret and {delete} deletes one.
- {stackupdate} updates the stack within its limit. It works only while an update is available.
- {check} asks the registries about this stack. It changes nothing in the stack.
- {restore} restores an older backup.
- {cancelrun} cancels the run of the stack that is going, after a question. It is offered only while a run is going.
- {stackremove} removes the stack for good, with its data, after you typed its name. It is offered for stacks of the system engine.
- {rollback} goes back to the state before the last update. It needs a successful update run.
- {promote} takes over the versions of another stack.
- {netjoin}, {netleave} and {netadopt} manage the join of a service to the proxy network. They work where the Network panel shows a state they act on.
- {movecheck} shows what moving the stack to another host takes along and what stops it. It only reads.
- {stackexport} writes the stack into an encrypted file, to move it to another host, after a passphrase and a question.
- {hookadd} and {hookremove} manage webhooks. They work once a webhook receiver is set up.
- {grantadd} and {grantremove} manage grants.
- {containerlogs} opens the log of the containers and {files} the files of the stack folder.
- {statsperiod} changes the period of the Resource use panel. It only reads.

The Major panel appears while a newer major version is known. It lists each major release with its link and an excerpt about breaking changes and migration, never the whole note. The excerpt is text of the release author, shown under a line that says so, and it can miss a breaking change, so read the full notes at the link.

{updatemajor} asks first. Above the question the preview shows the same excerpts and says what the check of the stack proves: with an HTTP check only that its target answers or contains its text, without one only that the containers run. A success does not prove a working migration. Yes stands once the notes are read or their read has failed. The preview then says "Release notes not read" and shows the link when one is known.

The Resource use panel shows what the stack and each of its containers used over the last 24 hours, 7 days (the first choice), 30 days or 90 days: memory, CPU and processes, each with the peak and the value that stayed below in 95 of 100 readings ("usually at most"), and for a container its limit or "no limit" and the share of the limit the peak used. From 80% of a limit the line is marked as a warning. The panel also says when a limit was reached, and from when the values exist if the history is shorter than the period. For a period of more than two days the values of the whole stack are an upper limit. The panel is absent on a service that does not keep the history. CPU is in percent of one core, so 100% is one core.

A container that failed on at least 3 days of a week at the same time of day, within 30 minutes, shows as a pattern above the panels, with the usual time and the latest failures. A scheduled job inside the container is often the cause. Qatlas Host then reports its single failures together every 7 days, until 7 days pass without one.

A container that stayed at 80% of a limit or more for 10 minutes, or whose process limit refused a process, is a warning in the Functions panel (resource-limit-near) with a suggested limit as a line for the compose file; the Overview names the stack and the channels get the event of the same name. A container without a memory or process limit is only a hint there (resource-limit-missing), with a suggestion, and not in the Overview.

The Size panel warns when the free space where backups are kept is below the expected backup. It appears once the service has measured the stack.

Details: `qhost help stack-settings`, `qhost help backups`, `man qhost-container-stats`
