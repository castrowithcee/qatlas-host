---
title: Check of a stack
order: 5
keywords: [check, health, http, containers, ready within, compare images]
screens: ["title:title.checkform"]
---
# Check of a stack

This form sets when the stack counts as healthy after a deployment. Saving changes only the check. The check acts from the next deployment, the comparison from the next promotion.

- The form is a page of the stack detail and reads the settings each time it opens. Its fields show at once, {down} or a click leads into it, and {checkform} opens it with the focus in it.
- {next} and {prev} move between the fields. {enter} chooses on or off in a choice field.
- Container check: on means the stack counts as healthy only while all its containers run.
- HTTP check: on means the address or service below must answer as expected. Off ignores the fields below it.
- Address (URL): an absolute http or https URL. Expected status: 100 to 599, 200 by default. Ready within: how long a run waits after the start for the stack to be ready, 1s to 60m, for example 5m.
- Service, Port of the service, Path, Scheme: instead of an address, a service of the compose file and the port it listens on in its container, resolved anew at every check without proxy or DNS. Path is / by default, https does not check the certificate. A rootless engine needs the port published. Give either an address or a service.
- Answer must contain and Answer must not contain: optional fixed texts, up to 1024 bytes, checked in the first 64 KiB of the answer. Case matters. The check is green only when the status and both texts match. A failure names the missing condition, never the content of the answer.
- Compare images on promotion: on means taking over versions into this stack is refused unless its images are the ones the source runs, by fingerprint. Off by default.
- Suggested check: for a stack without an HTTP check the form lists suggestions for a service with a port, marked as not saved. A suggestion from the list of known images names a path and texts that show the application is ready. One for an unknown image only checks that something answers and is marked weak. Choose it in the last field to fill the fields above. It becomes the check only when you save. {checkprobe} asks the container of the stack once for the chosen suggestion and shows only the status and whether the texts were found, never the answer.
- {save} checks the values and opens a question that lists only the changed fields with old and new value. A save without a change is refused.
- {yes} commits the new settings in the stack folder and pushes where the folder has a remote. {no} or {enter} cancels.
- {back} discards the changes and leads to the sub-tab line. With changes it asks first, as does a change of page or area.

What the HTTP check means for the observation after a major update is explained at Observation in the update rules form.

Details: `qhost help stack-settings`, `qhost help promote`
