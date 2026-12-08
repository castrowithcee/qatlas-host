---
title: Update progress
order: 15
keywords: [update, progress, step, run, log]
screens: [deployment/stacks/progress, title:title.updatedone]
---
# Update progress

After you confirm an update, this view shows how it goes. The stack being updated stands first with its runs and their steps, such as pull, backup, up and check, with how long each took. The other stacks follow with their state, below them the log of the latest run, which is only shown. An update over several major versions makes one run per version.

- {back} closes the view. The update runs on. {enter} on the row of a stack of the update opens the view again.
- {enter} opens the log of the run shown in Runs.
- {up}, {down}, {pageup}, {pagedown}, {first} and {last} scroll the log. {last} resumes following.
- {search} searches the log. {log.next} and {log.prev} jump between matches.
- {log.follow} switches following the newest line. {log.wrap} wraps long lines. {log.time} shows the time column.

The view reads the service every second. Once the update ends, the title says how many stacks ended well.
If the update ends while the view is closed, a message titled Update finished says how it ended, with a line per stack. {no} closes it. {showlog} opens the run in Runs, or the list of runs when there were several.

Details: `qhost help runs`
