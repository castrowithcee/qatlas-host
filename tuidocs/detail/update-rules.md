---
title: Update rules of a stack
order: 2
keywords: [update rules, run time limit, mode, ceiling, trigger, tag filters, changelog, observation]
screens: ["title:title.updaterules", "title:title.tags", "title:title.changelog"]
---
# Update rules of a stack

This form sets how the stack is updated: mode, ceiling, major jump, observation, run time limit, trigger, promote source and, per image version variable, a tag filter and a changelog repository. Saving changes only the update rules. The rules act from the next update.

- The form is a page of the stack detail and reads the settings each time it opens. Its fields show at once, {down} or a click leads into it, and {edit} opens it with the focus in it.
- {next} and {prev} move between the fields. {enter} chooses a value in a choice field.
- Run time limit: 5m to 6h, 30m by default. The wait for readiness of the HTTP check comes on top. A run over the limit before or in the container check is rolled back with the reason timeout.
- Tag filters and Changelog repositories are lists. {enter} or a click on the field opens its editor.
- {save} checks the values and opens a question that lists only the changed fields with old and new value. A save without a change is refused.
- {yes} commits the new rules in the stack folder and pushes where the folder has a remote. Meanwhile the form shows what it does with the seconds so far and takes no input except Ctrl+C. {no} or {enter} cancels.
- {back} discards the changes and leads to the sub-tab line. With changes it asks first, as does a change of page or area.

In the editor:

- {new} adds an entry, {edit} changes the one under the cursor, {delete} removes it and {back} closes the editor and writes the entries to the field.
- An entry names a variable of the stack and a regular expression, or a GitHub repository as owner/name. {save} applies the entry and {back} discards it.
- For a variable without an entry the editor lists a suggestion, marked as such. {edit} on it opens it as a new entry.
- A tag filter shows a preview of the matching tags, newest first, and the version qhost would choose. It asks the registry after a short pause in the typing. The Template choice fills the pattern, which you can edit freely.

Ceiling major always follows the newest version, also across major versions, and the major jump sets the way. For a single jump leave the ceiling and use {updatemajor} in the stack detail.
The question marks a change to mode automatic, ceiling major, major jump direct or observation off.
A failure within the observation time rolls the update back with its backup, so data written since is lost. Set it to cover the migration after a major update and set the HTTP check in the check form too, because a healthcheck that is already green does not catch its errors.
Nothing is stored before the form itself is saved. A suggestion is no setting until you apply it and save the form.

Details: `qhost help stack-settings`, `man qhost-stack-updates`.
