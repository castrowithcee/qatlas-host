---
title: Check of a stack
order: 5
keywords: [check, health, http, containers, ready within, compare images]
screens: ["title:title.checkform"]
---
# Check of a stack

This form sets when the stack counts as healthy after a deployment. Saving changes only the check and leaves update rules, backup and compose files as they are. {save} checks the values and opens a question that lists only the changed fields, each with its old and new value. A save without a change is refused. Its {yes} creates a commit with the new settings in the stack folder and pushes it where the folder has a remote. The check acts from the next deployment, the comparison from the next promotion. {no} or {enter} cancels.

- {next} and {prev} move between the fields. {enter} chooses on or off in a choice field.
- Container check: on means the stack counts as healthy only while all its containers run.
- HTTP check: on means the address below must answer as expected. Off ignores the fields below it.
- Address (URL): an absolute http or https URL. Leave it empty when you name a service.
- Service, Port of the service, Path, Scheme: instead of an address, a service of the compose file with the port it listens on in its container. Every check resolves it anew to the container, without proxy or DNS. Path starts with / (/ by default). Scheme is http, or https, which does not check the certificate. A rootless engine needs the port published in the compose file. Of several containers of the service each must answer. Give either an address or a service.
- Expected status: the HTTP status the address must answer, 100 to 599. 200 by default.
- Ready within: how long a run waits after the start for the stack to be ready, from 1s to 60m, for example 5m. The time of one request (request_timeout, 10s by default) is not in the form; the file and qhost stack settings set change it, and the form keeps it.
- Answer must contain and Answer must not contain: optional fixed texts, up to 1024 bytes, checked in the first 64 KiB of the answer. Case matters. The check is green only when the status and both texts match. A failure names the missing condition, never the content of the answer. Empty means not checked.
- What the HTTP check means for the observation after a major update is explained at Observation in the update rules form.
- Compare images on promotion: on means taking over versions into this stack is refused unless its images are the ones the source runs, by fingerprint. Off by default.
- {back} discards the form and asks first when something changed.
