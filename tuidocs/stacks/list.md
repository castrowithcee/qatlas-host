---
title: Stack list
order: 1
keywords: [list, folder, stack, fetch, release, add, deploy key, remote]
screens: [deployment/stacks]
---
# Stack list

Every stack folder is a row with its kind (clone or local) and its last poll, and the stacks of the folder stand below it. The detail of the marked folder shows its address and last poll. Without a folder the page points to adding one.

New stacks that a limit holds back stand above the list, one entry per source with their number and the limit. A click on the entry or {held} opens the decision about them.

On a folder row:

- {new} adds a stack folder, {stackimport} sets up a stack from an archive. {enter}, {left} and {right} fold and unfold the folder.
- {fetch} fetches the remote now and {edit} opens the deploy key of the folder. Both only for a clone.
- {remote} adds a remote to a local folder.
- {merge} merges the remote into the local commits of the same kind of folder, after a preview, and pushes the merge.
- {follow} follows the remote of a folder whose poll failed for commits the remote lacks, after a preview, and keeps them under a ref.
- {secure} makes the .git of a folder root-only when the row says git is not run there. Without root it runs `sudo qhost source secure`.
- {delete} releases the folder.
- {files} opens the files of the folder. {changes} opens its changes, where it has any, and {commit} commits them.

On a stack row:

- {enter} opens the stack, or the progress of the update that runs for it. {toggle} ticks it for an action.
- {stackupdate}, {deploy} and the further letter keys of the actions run an action on the ticked stacks, or on the marked one.
- {cancelrun} cancels the run of the marked stack after a question. It is offered only while the stack has a run that is going.
- {stackremove} removes the marked stack for good, with its data, after you typed its name. It is offered for stacks of the system engine, also for one that is marked removed.
- {check} asks the registries about the ticked stacks, or the marked one, each in its engine. {checkall} asks them about all stacks of all engines you may read. Both change nothing in the stacks.
- A stack for which the last two or more maintenance windows in a row ended skipped shows "N windows skipped in a row" in the Findings column in the warning colour; its detail gives the reason.
- A stack whose folder has uncommitted changes shows "uncommitted" in the Findings column in the warning colour, and the states carry the same mark. {changes} opens Deployment > Changes with the stack ticked, {commit} also asks to commit it, and the command `:diff` is another name of `:changes`. {changes} is also one of the actions of the page.

On every row:

- {search} filters the list. {reload} reads it again.
- {update} checks for a newer version of Qatlas Host and, after a question, installs it through sudo. The interface then offers to quit and has to be started again.
- {setupdeploy} sets up a deploy service, or opens the findings for one that does not answer.
- {menu} and a name go to another area.

In the file view of a folder, opened with {files}:

- {enter} opens a folder or a file. {search} filters the entries. A filter that starts with an asterisk searches below the shown folder.
- {back} clears the filter, goes up one folder, and at the root returns to the list.
- {new}, {rename}, {copy} and {delete} change files, {edit} edits the marked one. {changes} opens the uncommitted changes, where there are any, and {commit} commits them. After a save a notice says that nothing is committed yet. {reload} reads the folder again.

The Mode column adds, after a dot, the highest release step the stack updates to by itself: patch, minor or major, with major in the warning colour in the mode automatic. The State column shows "observed until HH:MM" while an update is under observation.
While the HTTP check of a stack does not pass, its state reads not ready in the warning colour. It ends when the check passes again, or with the rollback at the end of the observation time.
The folder .git and the settings in `.qatlas/qhost` are only read in the file view.

Details: `qhost help sources`, `qhost help stack-settings`, `qhost help containers`
