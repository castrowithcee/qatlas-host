package helptopics

// The short forms of the topics on stacks, their files, data and the repository. The complete text of each is the
// topic's own constant, shown in the manpage and with --agent.

const stackCapabilitiesShort = `qhost stack check reports, for each stack, which functions of qhost work with its files, which do not, why, and what a person would change. qhost never changes these files itself.

- The functions are deploy, update (mode automatic, manual or none), rollback, backup and redact. Each is listed as working or not.
- An image with a fixed tag, a digest or a floating tag such as latest is deploy only and is left alone; update needs a version variable in .env with a MAJOR.MINOR.PATCH core, and the stack settings.
- A finding is an error only when the stack cannot be deployed or a secret would reach a remote; everything else is a warning. The exit code is 1 when there is at least one error.
- A stack is named by its Compose project name, which is not necessarily its folder: COMPOSE_PROJECT_NAME in .env, else the name: of the compose files, else the folder name.
- Secret values are never shown or logged; the check reads only the key names of secrets.env.

Example:
- qhost stack check

The complete text is in the manual: man qhost.`

const stackSettingsShort = `The settings of a stack say how qhost updates, backs up and checks it. A stack without settings is deployed but never updated.

- They live in the stacks repository as .qatlas/qhost/<stack>.yaml, one file per stack, named by its Compose project name. Nobody edits the file by hand.
- Show and change them in the terminal interface (stack detail) or with qhost stack settings <stack>, settings set <stack> and settings remove <stack>.
- Sections: update (mode manual or automatic, trigger, ceiling, run limit, observation time, tag filters, changelog), backup (paths, volumes, command, retention), check (containers, HTTP check) and promote.
- Image versions stand as variables in the stack's .env; a fixed or floating tag leaves the image deploy only.

Example:
version: 2
update:
  mode: automatic
backup:
  paths: [data/db]

The complete text is in the manual: man qhost.`

const backupsShort = `A backup saves the data of one stack while it is stopped, so the copy is consistent. Backups are kept in the state directory of the service under backups/<stack>/<backup>.

- qhost stack backup create|list|restore <stack> saves, lists and restores; list runs without sudo for an administrator in the group qhost, the rest needs sudo.
- What is saved comes from the backup section of the stack settings; without it, every data folder and named volume of the stack, keeping 3 backups.
- Every deployment run of a stack with a backup makes one and restores it when the run is rolled back.
- A backup belongs to the engine it was made in; a restore in an engine with another user namespace is refused.
- qhost stack rollback <stack> <run> --restore-data|--keep-data sets the image versions back to before an update and pins the stack.

Examples:
- sudo qhost stack backup create shop
- sudo qhost stack backup restore shop <backup>

The complete text is in the manual: man qhost.`

const containersShort = `qhost container list and show read the containers of the whole host from the container engines and change nothing; start, stop and restart act on one container.

- Listing, showing and logs run without sudo for an administrator in the group qhost; start, stop and restart need sudo, except a restart a grant covers.
- Groups are own (a stack of the repository), foreign, single (no Compose project) or conflict; the engine of each is system or rootless:<user>.
- qhost container logs <name> reads the output; --since, --until, --tail and --follow narrow it, and secret values are masked.
- --metrics adds CPU and memory; an action asks first, and without a terminal --yes is required.
- The failure monitor checks own stacks on container events and repairs a failure by restarts.
- qhost container stats <stack> shows the peaks and typical values of CPU, memory and processes over a period.
- qhost container metrics-settings sets how long the history of the container resources is kept.

Examples:
- qhost container list --metrics
- sudo qhost container restart shop-web-1

The complete text is in the manual: man qhost.`

const promoteShort = `qhost stack promote <source> <target> sets the image versions of the target stack to those the source stack runs, as one secured run of the target. It needs sudo and the service must run.

- The setting update.promote_source of the target names the source, so qhost stack promote <target> needs no source argument.
- The versions come from the .env of the commit the source deployed last; images are matched by repository, not by variable name.
- The target rules are those of qhost stack update --version: a lower version, a pinned or stopped stack or one with local changes is refused.
- A source whose last run did not succeed, or that is not healthy, is refused.
- Without --confirm the command only shows a preview; --confirm --source-commit <commit> runs exactly that commit.

Examples:
- sudo qhost stack promote staging production
- sudo qhost stack promote production --confirm --source-commit <commit>

The complete text is in the manual: man qhost.`

const dataDirectoriesShort = `A data directory is a bind mount source inside the stack folder that git does not track, for example ./data/db. If it is missing when a container starts, Docker creates it owned by root.

- A missing directory of a service that does not run as root stops the run with the finding data-dir-missing, which lists the paths and the suggested owner.
- The finding clears and the same commit runs by itself as soon as all listed directories exist. Nothing is created without you.
- qhost stack datadir <stack> [--owner UID:GID] [--mode 0750] --yes creates them and starts a run; the terminal interface does the same after a question.
- Existing directories are never changed and nothing outside the stack folder is touched.

Example:
- sudo qhost stack datadir shop --owner 1000:1000 --yes

The complete text is in the manual: man qhost.`

const troubleshootingShort = `Every file qhost stores carries a format number. A file with a missing, newer or too old number, or one that is damaged, is not read, and qhost never overwrites, moves or deletes it.

- The message names the file and the numbers; qhost doctor names a damaged file.
- If the file belongs to the core state of a service (stack folders, notification state, maintenance window), the service does not start, and qhost status names qhost doctor as the next step.
- A newer number means a newer qhost wrote the file: install that version again; qhost update status shows what is installed.
- A damaged file cannot be read by any version.

Example:
- qhost doctor

The complete text is in the manual: man qhost.`

const repositoryShort = `The service clones the stacks repository over SSH with its own deploy key and its own known_hosts file. Host key checking is always strict.

- Bind it with qhost key generate (or key set), enter the public key as a deploy key with write access in the git platform, then qhost repo set <ssh-url> --dir <path>.
- On first contact the host key and its fingerprint are shown; confirm at a terminal, or pass --fingerprint SHA256:... without one. qhost repo probe shows it without storing anything.
- The deploy key must be allowed to push tags; blocking tags under qhost/ ends each run with the finding tag-rejected.
- A folder that does not exist is created only after you confirm its exact path; another folder becomes a further stack folder with its own key.
- A host key that differs from the pinned one aborts every command; qhost repo probe shows both fingerprints, and sudo qhost repo rekey replaces the pinned one after you verified the new one.

Example:
- sudo qhost repo set <ssh-url> --dir /opt/stacks

The complete text is in the manual: man qhost.`
