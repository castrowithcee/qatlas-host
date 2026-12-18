package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(50, helptopics.Topic{Name: "repository", Short: "Binding the stacks repository and trusting its host key", Text: repositoryShort, Full: repositoryTopic})
}

const repositoryTopic = `The service clones the stacks repository of the host over SSH with its own deploy key and checks the server with its own known_hosts file; the system's SSH configuration and known hosts are not used. Host key checking is always strict.

Binding:
- qhost key generate (or qhost key set for a key you already have), then enter the public key as a deploy key with write access in the git platform; qhost pushes its version and revert commits and the run tags with it
- The deploy key must be allowed to push tags. Do not block creating or deleting tags under qhost/ with tag protection rules or hooks, or each run ends with the finding tag-rejected (see qhost help runs)
- qhost repo set <ssh-url> --dir <path> [--engine <engine>]: the URL is user@host:path or ssh://[user@]host[:port]/path; --dir names the stack folder, is required and has no default
- On first contact the host key and its SHA256 fingerprint are shown. At a terminal you confirm it by answering the question (default no). Without a terminal, pass the expected fingerprint: --fingerprint SHA256:...
- Compare the fingerprint with the one the git platform publishes before you confirm it.
- qhost repo probe <ssh-url> shows the host key, its fingerprint and whether it is pinned without storing anything (run with sudo); pass the fingerprint you verified to --fingerprint of repo set, source add, source remote or source compare.
- The stack folder is any absolute path, for example on another disk; each host chooses its own. It must be empty or already a clone of the same URL. Another folder becomes a further stack folder next to the earlier ones, with its own deploy key from qhost key generate --dir <path> or qhost key set --dir <path>; a bound folder is never rebound to another URL.
- A folder that does not exist is created only after you confirmed its exact path: answer the question at a terminal, or pass --create without one. It gets the mode 0755 and is owned by root:root, or with --engine rootless:<user> by that user. Neither the installer, the service nor an update creates a stack folder.
- --engine <engine> names the Docker engine of the stack folder: system (the default) or rootless:<user> for a user whose deploy service instance is set up. That instance clones and deploys the folder (with its own deploy key and known hosts), and the drop-in below is the one of its unit qhost-deploy@<user>.service.d.
- The service runs sandboxed and may write only where the systemd drop-in /etc/systemd/system/qhost-deploy.service.d/10-stack-folders.conf allows it. repo set adds the folder there as ReadWritePaths=-<path> (entries are only ever added), reloads systemd and restarts the service once, as soon as no run is in progress; a run that still works after ten minutes ends the command instead. A bound folder without that entry, as after an update from an older release, is added when you next run qhost as root.
- The terminal interface offers the same steps in Deployment > Stacks, also without sudo: there each step that needs root runs as sudo qhost after a question that shows the command.
- qhost repo set is the short form of qhost source add for cloning into an empty or missing folder and for taking over an existing clone; source add also binds a repository without a remote (see qhost help sources).

Afterwards:
- qhost repo fetch: fetch new commits into the remote-tracking branch and report whether the working copy is behind; the working copy itself is not changed
- qhost stack list: list each stack with its image version variables, their values, its update mode (none without settings) and its update trigger with the interval for interval
- A host key that differs from the pinned one aborts every command. Nothing replaces the pinned key on its own: qhost repo probe <ssh-url> then shows the pinned and the presented fingerprint, and after you verified the new one with the git platform's operator, sudo qhost repo rekey <ssh-url> --from <pinned fingerprint> --to <presented fingerprint> replaces the pinned key of that host. The address must be the one of a bound repository, both fingerprints are required and checked again against the file and the server, --yes does not replace them, and the old known_hosts stays next to the new one as a backup. Undo it by running rekey again with the fingerprints swapped. Neither a proposal nor a standing grant can do this.`
