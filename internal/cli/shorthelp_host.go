package cli

// hostShortHelp is the short form of the commands about the program itself, the services, containers, credentials,
// grants and diagnosis.
var hostShortHelp = map[string]string{
	"": `qhost is a platform of modules for a Linux host. It runs as a service and manages the host through modules: host administration, and the deployment of its Docker stacks from a stacks repository, which keeps them rolled out and up to date.

Example:
  qhost status`,

	"agent-guide": `agent-guide prints the guide for agents that matches this version of qhost: what an agent may read, change and propose, the rules for every module, the machine-readable outputs and a map to the help of each module.

- It is Markdown in the open SKILL.md format, so any agent that reads that format can take it over. It needs no sudo.
- With --write <folder> it writes <folder>/qhost/SKILL.md instead of printing; the folder must exist and no link is followed.
- An existing SKILL.md is never replaced unless --overwrite is given.

Example:
  qhost agent-guide --write /home/alice/skills`,

	"audit": `audit shows the action log that the host service keeps: one entry per request on its channel and per change of the host.

- An entry has time, user ID of the client, action, result with error code and duration, never an argument or a secret value.
- --service deploy shows the log of a deploy service instead; --engine chooses it.
- --since and --until take a duration (90s, 15m, 2h) or a time; --action, --result and --limit narrow it.
- It changes nothing and needs no sudo for an administrator in the group qhost. 'audit verify' checks the hash chain.

Example:
  qhost audit --since 2h --result failure`,

	"audit verify": `verify checks that the entries of the action log chain together without a change, a swap or an undocumented deletion.

- It walks every day file of the log and shows one row per day.
- A broken chain ends with exit code 1 after the report.
- --service deploy checks the log of a deploy service; --engine chooses it.
- It changes nothing and needs no sudo for an administrator in the group qhost.

Example:
  qhost audit verify`,

	"container": `The container commands read every container of the host from the container engine.

- Groups are the stacks of this host (own), other Compose projects (foreign) and containers of no project (single).
- list, show and logs change nothing; start, stop and restart act on one container after a question.
- list, show and logs need no sudo for an administrator in the group qhost; start, stop and restart need sudo, except a restart that a grant for container.restart covers.
- stats shows the peaks and typical values of CPU, memory and processes of a stack over a period.
- metrics-settings sets how long the history of the container resources is kept.
- See 'qhost help containers'.

Example:
  qhost container list`,

	"container list": `list shows each group with its kind, name, state, uptime and restart count, and below a stack or project its containers with their images.

- The state is the worst of the group: unhealthy, restarting, stopped, starting, running or ok.
- restarts counts those of the container engine, qhost_restarts those qhost made in the last 7 days to repair a failure.
- --metrics adds CPU and memory of the running containers and may wait up to two minutes; the history with peaks is 'qhost container stats'.
- On a host with several deploy services it asks all of them; each entry shows its engine.
- As root it also lists containers of Docker engines without a deploy service, read-only; without root it says they are shown only with sudo.
- A foreign project with the name of a stack of this host, started from another folder, is marked as a conflict.

Example:
  qhost container list --metrics`,

	"container logs": `logs shows what a container wrote to stdout and stderr, or with --stack the merged output of all containers of a stack, ordered by time.

- Secret values of the stacks are masked and control characters replaced.
- --since and --until take a duration (90s, 15m, 2h) or a time; --tail shows the last n lines (default 100, 0 for all).
- --follow keeps running and ends with Ctrl-C.
- When several engines have the name, it stops and names them; --engine chooses one.

Example:
  qhost container logs --stack shop --tail 50`,

	"container stats": `stats shows, for each container of a stack, memory, CPU and processes over a period: the peak, p95, the limit and the use of the limit.

- --since sets the period back from now, 1h to 1825d (default 7d).
- p95 means 95 of 100 readings were not higher: what is typical without a rare spike. Use is the peak in percent of the limit; '-' means no limit.
- Memory is without page cache; CPU is in percent of one core (100 is one core).
- The last column counts what the limits did; the rows of the stack add the containers at each point in time.
- A period older than 48 hours uses hourly values, so the stack is an upper bound; the command says from when the data exists.
- It needs no sudo for an administrator in the group qhost; --engine chooses the deploy service when several have the stack.

Example:
  qhost container stats shop --since 30d`,

	"container metrics-settings": `The deploy service reads CPU, memory and processes of the running containers of its stacks every minute.

- The readings of single minutes are kept for 48 hours, then one value per hour (lowest, mean, highest, 95th percentile); the hours are kept for 90 days by default.
- --hours sets 7d to 1825d; a shorter retention deletes the surplus at once, and the running service follows without a restart.
- set needs sudo; show needs no sudo for an administrator in the group qhost.

Example:
  sudo qhost container metrics-settings set --hours 180d`,

	"container metrics-settings show": `show names how long the readings of the minutes and the hourly values of the container metrics are kept.

- Every deploy service keeps its own history: without --engine the system engine is used, else the only instance.
- It needs no sudo for an administrator in the group qhost.

Example:
  qhost container metrics-settings show`,

	"container metrics-settings set": `set changes how long the hourly values of the container metrics are kept, from 7d to 1825d.

- A shorter retention deletes the surplus at once and cannot be undone. The readings of single minutes always stay 48 hours.
- --engine chooses the deploy service when there are several.
- Run it with sudo.

Example:
  sudo qhost container metrics-settings set --hours 180d`,

	"container show": `show takes the name or the ID of a container and shows its group, state, ports, mounts, networks and labels.

- The names of the environment variables are shown, never their values.
- It shows where the state comes from: the health check command, interval, timeout, retries and the last run, or 'no health check'. Command and output are masked.
- When several engines have the name, it stops and names them; --engine chooses one.

Example:
  qhost container show shop-web-1`,

	"container start": `start starts a stopped container and waits up to a minute until it runs and, if it has a health check, is healthy.

- A container that already runs is left as it is.
- It takes the name or the ID of any container of the host. A container of a stack with an active run is refused.
- It asks first (default no); without a terminal it needs --yes, with --agent always.
- When several engines have the name, --engine chooses one.

Example:
  sudo qhost container start shop-web-1`,

	"container stop": `stop signals a container to end and kills it after ten seconds.

- A container that is already stopped is left as it is.
- It takes the name or the ID of any container of the host. A container of a stack with an active run is refused.
- It asks first (default no); without a terminal it needs --yes, with --agent always.
- When several engines have the name, --engine chooses one.

Example:
  sudo qhost container stop shop-web-1`,

	"container restart": `restart stops a container as stop does, starts it and waits up to a minute until it runs and, if it has a health check, is healthy.

- It takes the name or the ID of any container of the host. A container of a stack with an active run is refused.
- It asks first (default no); without a terminal it needs --yes, with --agent always.
- A grant for container.restart lets an administrator run it without sudo.
- When several engines have the name, --engine chooses one.

Example:
  sudo qhost container restart shop-web-1`,

	"credential": `Credentials are stored by the service and never shown again.

- list reads and needs no sudo for an administrator in the group qhost.
- set and delete need sudo.
- Every deploy service keeps its own credentials; --engine chooses the engine.

Example:
  qhost credential list`,

	"credential set": `set stores the value of a credential under a name and replaces an existing one.

- It reads the value without echo at a terminal, otherwise from standard input; the value is never an argument.
- A name has 1 to 64 characters: lowercase letters, digits, '.', '_' or '-', starting with a letter.
- A value has 4 to 8192 bytes of text without control characters.
- --engine chooses the deploy service when there are several. Run it with sudo.

Example:
  sudo qhost credential set github.com`,

	"credential list": `list shows the names and the modification times of the stored credentials, never their values.

- Every deploy service keeps its own credentials: without --engine the system engine is used, else the only instance.
- It needs no sudo for an administrator in the group qhost.

Example:
  qhost credential list`,

	"credential delete": `delete removes the credential of a name from the store of the service.

- It cannot be brought back. It asks first (default no); without a terminal it needs --yes, with --agent always.
- --engine chooses the deploy service when there are several; a credential never reaches another engine.
- Run it with sudo.

Example:
  sudo qhost credential delete github.com`,

	"deploy-service": `The deploy service rolls out the stacks. It runs as root in a systemd sandbox beside the host service.

- It exists only after 'sudo qhost deploy-service setup'.
- The rootless Docker engine of a user gets its own instance, which runs as that user, after 'sudo qhost deploy-service setup --rootless <user>'.
- See 'qhost help deploy-setup'.

Example:
  sudo qhost deploy-service setup`,

	"deploy-service setup": `setup creates what the deploy service needs and starts it: its channel directory and the unit qhost-deploy.service, which it enables and starts.

- With --rootless <user> it sets up an instance for the rootless Docker engine of an existing user instead.
- It shows what it will do and the exact commands; without --confirm it stops there and changes nothing. With --confirm it asks on a terminal, and --yes answers.
- Only the steps still needed run, so a repeated setup changes nothing.
- Setting up needs root. See 'qhost help deploy-setup'.

Example:
  sudo qhost deploy-service setup --confirm`,

	"diagnose": `diagnose collects what a person or an agent needs to investigate a failure into one archive (tar.gz).

- It holds versions, the operating system, the state of the service, sources, stacks, 'stack check', the latest runs with logs, the service log of the last 24 hours, the containers and the report of 'doctor'.
- It holds no container logs, env files or compose files; secret values are masked.
- Without --out the file goes to the folder qhost in your home; --out names the file. It is new, mode 0600, and nothing is sent anywhere.
- The package holds the host name and paths: check it before you pass it on.

Example:
  qhost diagnose --out /home/alice/qhost-report.tar.gz`,

	"doctor": `doctor checks the host without asking a service that may not run: it reads files and asks systemd.

- Each finding has a severity (ok, info, warning, error or unchecked), what was examined, the cause and the next step.
- Checks cover the host service, deploy service and instances, webhook receiver, Docker engines, stack folders, owners, SELinux labels, transitions, stored state and program.
- At a terminal it then shows the repairs, asks once and repairs after a yes. A check whose prerequisite has a finding is not run and shows as unchecked.
- Without sudo, checks that need root show as unchecked.
- Exit code 0 when no finding is an error, 3 when one is, 1 when the command fails, 2 for a wrong use.
- --confirm repairs without a question, for agents and scripts. Without a terminal and without it, nothing changes.
- Repairs need root; findings named by ID restrict the report and the repairs to them.

Example:
  sudo qhost doctor
  sudo qhost doctor --confirm --output json    # in a script`,

	"grant": `A standing grant lets a person with root allow a user one action for one stack of a deploy service.

- The grantable actions are stack.restart, container.restart, update.check and update.run.
- list needs no sudo for an administrator in the group qhost; add and remove need sudo.
- See 'qhost help grants'.

Example:
  qhost grant list`,

	"grant add": `add records that a user may take an action for a stack without sudo.

- The user must exist and be an administrator in the group qhost; the stack must exist in the deploy service.
- --expires is a date YYYY-MM-DD, valid until the end of that day in UTC; without it the grant does not expire. An equal grant is not stored twice.
- It shows the plan first; without --confirm it stops there with exit code 2 and changes nothing.
- Run it with sudo.

Example:
  sudo qhost grant add alice stack.restart shop --confirm`,

	"grant list": `list shows the standing grants of one deploy service: id, user, action, stack, expiry, who made it and when, and the state.

- The state is valid, or the reason the grant is not applied: expired, stack-missing or user-changed.
- A grant that is not valid stays listed until it is removed.
- --stack and --user narrow the list. It needs no sudo for an administrator in the group qhost.

Example:
  qhost grant list --stack shop`,

	"grant remove": `remove withdraws the grant with that ID, also one that is no longer valid.

- 'grant list' shows the IDs.
- It shows the grant first; without --confirm it stops there with exit code 2 and changes nothing.
- Run it with sudo.

Example:
  sudo qhost grant remove <id> --confirm`,
}
