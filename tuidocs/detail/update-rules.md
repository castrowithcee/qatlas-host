---
title: Update rules of a stack
order: 2
keywords: [update rules, run time limit, mode, ceiling, trigger, tag filters, changelog, observation]
screens: ["title:title.updaterules", "title:title.tags", "title:title.changelog"]
---
# Update rules of a stack

This form sets how the stack is updated. Saving changes only the update rules and leaves backup, check and compose files as they are. {save} checks the values and opens a question that lists only the changed fields, each with its old and new value. A save without a change is refused. A change to mode automatic, ceiling major, major jump direct or observation off is marked. Its {yes} creates a commit with the new rules in the stack folder and pushes it where the folder has a remote. The rules act from the next update. {no} or {enter} cancels.

- {next} and {prev} move between the fields. {enter} chooses a value in a choice field.
- Mode: automatic updates in the maintenance window, manual only on request.
- Ceiling: the largest version step taken by itself, patch, minor or major.
- Major jump: stepwise goes one major version at a time, direct jumps to the newest.
- Observation (minutes): a failure within this time after an update first gets a restart and then rolls the update back with its backup, so data written since the update is lost. Set it to cover the migration after a major update. A healthcheck that is already green during the migration does not catch its errors, so also set the HTTP check in the check form. 0 is off, at most 1440.
- Run time limit: the longest a run may take, for example 30m or 2h, from 5m to 6h. The wait for readiness of the HTTP check comes on top. A run that exceeds the limit before or in the container check is rolled back with the reason timeout and reported with it.
- Trigger: Maintenance window, Polling or Webhook only. The interval of 30 to 86400 seconds counts with Polling only.
- Promote source: the stack whose versions are taken over by default. Empty for none.
- Tag filters and Changelog repositories are lists. {enter} or a click on the field opens its editor.
- Tag filters are optional. Without one, qhost takes only complete versions MAJOR.MINOR.PATCH, never a pre-release and never a moving tag such as latest or 2, and only tags with the same prefix (the text before the version, such as v, version-v or none), the same variant (the text after the version, such as -alpine) and the same build marker (-ls<n>, -r<n> or none) as the running version. A higher build of the same version counts as an update. A filter narrows that further and is not anchored: it matches anywhere in the tag, so write ^ and $ yourself.
- Changelog repositories are optional. Without an entry, qhost takes the repository from the image label org.opencontainers.image.source.
- {back} discards the form and asks first when something changed.

In the editor, {new} adds an entry, {edit} changes the one under the cursor, {delete} removes it and {back} closes the editor and writes the entries to the field. An entry names a variable of the stack and a regular expression, or a GitHub repository as owner/name. {save} applies the entry and {back} discards it. Nothing is stored before the form itself is saved.

For a variable without an entry, the editor lists a suggestion, marked as such. For a tag filter it shows what the filter lets through, for a changelog repository the repository named by the image label of the running version. {edit} on a suggestion opens it as a new entry. A suggestion is no setting: without applying it and saving the form, the variable has no filter or repository, as before.

While a tag filter is edited, a preview shows the matching tags, newest first, and the version qhost would choose. It asks the registry after a short pause in the typing, not per key. If the service cannot answer, the preview says so and the form stays usable. The Template choice fills the pattern with SemVer, CalVer, a prefix or an ending. Edit the pattern freely afterwards.
