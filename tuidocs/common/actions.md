---
title: Stack actions
order: 1
keywords: [update, deploy, pause, unpause, pin, unpin, resume, check, check all, start, stop, restart, confirm, preview, result]
screens: [action:stackupdate, action:deploy, action:pause, action:unpause, action:pin, action:unpin, action:resume, action:check, action:checkall, action:stackstart, action:stackstop, action:stackrestart]
---
# Stack actions

Every action on stacks asks first and reaches the service only after your answer. The same questions appear for start, stop and restart in Containers.

- {yes} runs the action.
- {no} cancels. {enter} also cancels, so a stray key does nothing.
- Update opens a preview of the versions that change and the release notes first. Scroll it with {up}, {down}, {pageup}, {pagedown}, {first} and {last}. {yes} appears once every changelog is read or has failed. The table shows a newer major version beside an update inside the ceiling, as "1.4.2 · newer 3.0.1". The stack detail updates to it once with {updatemajor}: the preview names the target and the way (update.major), shows the excerpts of the major release notes, says what the check of the stack proves, offers {yes} once the notes are read or their read has failed, and reminds you of the observation. It always runs with root or sudo, never by a grant, and leaves the ceiling as it is.
- Check asks the registries for newer versions and changes nothing in the stacks. It sends requests to registries outside the host.
- The result lists each stack as ok, failed or not run. {no} closes it. {showlog} opens the run in Runs, where a run was started. A stack refused for uncommitted changes adds the answer {showchanges}, which opens Deployment > Changes with the stack ticked.

Without root, a second question shows the exact sudo command of each stack.

During the observation after an update, the question also says when it ends and what the action does to it. It only warns.

Start, stop and restart end at the first failed stack and mark the rest as not run.

Details: `qhost help stack-settings`, `man qhost-stack-update`.
