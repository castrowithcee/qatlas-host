package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(70, helptopics.Topic{Name: "stack-capabilities", Short: "What qhost can do with a stack's files, and what qhost stack check reports", Text: stackCapabilitiesShort, Full: stackCapabilitiesTopic})
}

const stackCapabilitiesTopic = `qhost stack check reads the working copy of the stacks repository and reports for each stack which functions of qhost work with its files, which do not, why, and what a person would change. qhost never changes these files itself. The TUI shows the same report at the end of the stack detail.

Functions, in this order:
- deploy: works when qhost can read the stack: its compose files exist and are safe, its settings are valid, secrets.env, if there is one, is a regular file of at most 1 MiB, and every image version variable has a value. An .env with lines qhost cannot parse still deploys, unless such a line is a COMPOSE_ setting, because Compose reads it itself; the stack is then deploy-only.
- update, with the mode automatic, manual or none: works when the stack deploys, qhost can read .env, at least one image takes its version from a variable in .env whose value has a MAJOR.MINOR.PATCH core (SemVer or CalVer, x.y.z) with any prefix, variant and build, such as apache-2.44.0, v1.2.3-alpine or 26.09.1-ls287, and is not a pre-release, and the stack settings exist. Without settings the mode is none and updates are not switched on. An image with a fixed tag, a digest, no tag or a floating tag such as latest is deploy only and is left alone, and so is an image that is one variable as a whole with a default, such as ${DB_IMAGE:-name:1.2.3}, which the check shows resolved; the check names such images in every update mode, also when updates are not switched on. A version that only comes from a default in the compose file stops the update of the whole stack. A variable that is the tag of several images is no obstacle: the check notes it, and the update only chooses versions all those images have and moves them together.
- rollback: the rollback with data. A failed run of a stack that was deployed before is rolled back by a revert commit that sets only the folder of its stack back to the deployed state; other stacks of the same commit stay on their new state, and a new stack is stopped, not removed. It restores the data only when the stack has a backup (a backup section or the default, see qhost help backups), from the backup the run made before the change, only for the stack that failed; otherwise only the folder of the stack goes back.
- backup: works when the stack has a backup section or the default (the data folders that exist and the named volumes) and neither backup.enabled: false nor the switch of the host turns it off, every backup path is a data folder or lies below one, and the stack name has lowercase letters, digits, - and _ only and at most 63 characters (see qhost help backups).
- redact: the values of secrets.env and of the .env keys whose name contains PASSWORD, SECRET, TOKEN or KEY are replaced by [redacted] in the outputs of this stack: its run logs, its notifications, its stack actions, and the free text of its containers such as logs and health check output. The service log, which spans all stacks, replaces the secrets of every stack. Names, images, projects, paths and networks are never replaced, in any output. It does not work for a secrets.env that is a link, too large or not readable by the service, and finds nothing when the stack has neither.

Findings (rule ID, severity):
- missing-compose-file (error): a file named in compose.files or COMPOSE_FILE does not exist
- invalid-compose-file (error): a compose.files or COMPOSE_FILE entry is unsafe or not a regular file
- invalid-rules-file (error): the stack settings are invalid
- unreadable-stack (error, or warning for an .env qhost cannot parse): a file of the stack cannot be read
- unreadable-secrets-env (error): secrets.env is a link, too large, or not readable by the deploy service; for the last the fix is group read permission for the group of the service account (chgrp, chmod g+r), which qhost source add sets when it takes a folder over
- unset-image-variable (error): an image version variable has no value, so the image has an empty tag
- tracked-secrets-env (error with a remote, else warning): git tracks secrets.env, so its secrets reach the remote
- unknown-rules-variable (warning): update.tags or update.changelog names a variable no image uses as its tag; the entry has no effect and the stack stays deployable and updatable. To rename a version variable, add the settings for the new variable, commit the compose files and .env, then remove the settings of the old one
- duplicate-key (warning): a key stands in both .env and secrets.env; keep it in one file
- secrets-env-not-ignored (warning): .gitignore does not cover secrets.env
- tracked-data (warning): git tracks files below data/
- writable-file-not-saved (warning): a single file inside the stack folder is mounted writable; a backup saves only folders, so move it into a data folder
- data-dir-not-saved (warning): backup.paths leaves out a data folder of the stack
- old-rules-file (warning): the stack folder holds a qhost.yaml, which is no longer read; set the stack settings instead and delete it
- ignored-stack-folder (warning): a subfolder holds a compose file but is part of the one stack whose compose file is in the root of the stack folder
- weak-healthcheck (warning): the stack has no check.http and every healthcheck of its compose files only tests that something answers (curl or wget, nc -z, a connection to /dev/tcp on localhost), so a deploy counts as healthy while the stack serves an error page; set check.http with contains. A healthcheck that only the image defines is not checked, as qhost reads no image
- slow-first-probe (warning): a running container of the stack has a healthcheck whose first probe is due more than 2 minutes after the start, so the container reports starting until then and a deploy waits that long, or ends at once when the run has less time left; set healthcheck.start_interval or a shorter healthcheck.interval in the compose file. The check reads the containers that run now, so a stack that is not running is not checked
- unmet-http-target (warning): the service of check.http is missing in the compose files or, with a rootless engine, publishes no port for it, so until the stack meets the target every run ends as not ready and an update is rolled back after the observation time.
- no-content-check (hint): the stack has a port in its compose files, no check.http and no healthcheck in its compose files that tests what the application answers, so a deploy counts as healthy as soon as the containers run. A hint is no finding: it is no error or warning, it is counted in neither, and it changes no exit code. qhost stack check <stack> --suggest proposes the check: the service of the image with a version variable or, without a single choice, each service with a port, the port from expose or ports of the compose files or else from the ports of the image as the running container reports them (a rootless engine needs a published port), and path, status and texts from a list of verified images in qhost. An image not on the list gets only the path / with status 200, marked weak, which shows that something answers and not that the application is ready. The suggestion is stored nowhere and applies only once saved as the stack setting check.http; with --probe each suggestion is also requested once at the running container of the stack, and only the status and whether the texts were found are shown. stack check itself makes no request

The warning open-secrets-env means other users can read or write secrets.env (o+r or o+w), also in a folder that was taken over; remove those permissions. qhost source add and qhost source move do that after you confirm the preview, which lists the change. A finding is an error only when the stack cannot be deployed or a secret would reach a remote; everything else is a warning, a hint or only part of the functions. The exit code is 1 when there is at least one error. Per stack one row also shows the stored sizes and, when the space free for the next backup is low, a warning; neither changes the exit code (see qhost help backups).

Layout of a stack folder:
- one or more compose files: the list compose.files in the stack settings, else COMPOSE_FILE in .env (entries separated by ':', or by COMPOSE_PATH_SEPARATOR), else the first of compose.yaml, compose.yml, docker-compose.yaml, docker-compose.yml
- .env (optional): non-secret values such as image versions, domains, ports, COMPOSE_FILE and COMPOSE_PROJECT_NAME
- secrets.env (optional): the secrets, set with qhost stack secret set or in the stack detail of the TUI; kept out of git with .gitignore
- data/ (optional): the data directories of the host, kept out of git

A stack is named by its Compose project name, which is not necessarily its folder: COMPOSE_PROJECT_NAME in .env, else the top-level name: of the compose files, else the folder name. This name is used by every command. When the project name of a deployed stack changes, both names get the finding project-renamed and nothing is deployed automatically: the old project keeps running and is not stopped. qhost stack deploy <new name> is the decision to start the new project next to the old one, with new volumes prefixed by the new name; the old project must be stopped by a person.

Secret values are never shown or logged; the check reads only the key names of secrets.env. Compose runs with --env-file for each of .env and secrets.env that exists.`
