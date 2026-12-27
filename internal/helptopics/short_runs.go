package helptopics

// The short forms of the topics on the maintenance window, the runs and the overview. The complete text of each is
// the topic's own constant, shown in the manpage and with --agent.

const maintenanceWindowShort = `In the maintenance window every deploy service asks the registries for the versions of its stacks and updates the stacks in automatic mode, one after another in name order.

- One window is set for the whole host; a deploy service can have an own one instead and can follow the host again. Without any, the default is every day at 03:00 for 2 hours in local time.
- sudo qhost window set [--days D] [--start HH:MM] [--duration T] [--zone Z] changes the host window, with --engine <id> the own window of one service; sudo qhost window reset --engine <id> removes it; qhost window show lists them.
- The host window is the deployment place of the schedule of the host (qhost schedule show: backup at the anchor, deployment and updates of the host one and two gaps later); sudo qhost window set moves the anchor so the deployment lies at the wanted time.
- The host window is the file /etc/qhost-deploy/window.json, written only by the client under sudo; nobody edits it by hand.
- A running service follows a change within seconds. A missing or damaged file means the default window and a warning in window show.
- A stack whose check failed for a transient reason (the registry limits requests, cannot be reached, does not answer in time or reports a server error) is asked again after the others, with a wait from one minute up to 15 minutes, while the window is open; if it still fails, the notification check-failed is sent.
- Once a run of the window ends not-ready, no further stack begins until it opens again; once it has closed, nothing new begins.
- The windows of all deploy services of a host run one after another; a window waits for the one before at most until it closes, and window show names what it waits for in waiting_for.

Examples:
- sudo qhost window set --days mon,thu --start 02:30 --duration 3h
- qhost window show

The complete text is in the manual: man qhost.`

const runsShort = `A run deploys a stack at one commit: manually, on a new commit, by the maintenance window, by a webhook, or as the rollback of a failed update. qhost stack runs lists the runs and qhost stack log <run> prints the log of one.

- Results: succeeded, failed, rolled-back, rollback-failed and not-ready, when the containers run but the HTTP check of the stack did not get its answer within check.http.ready_within.
- A failed container check rolls back at once; a red HTTP check alone does not, the commit stays deployed and no tag is set. Before a rollback stops the containers, the run log gives the last lines of the log of each container that is not ready.
- A run exceeding update.run_limit fails with the reason timeout and rolls back.
- sudo qhost stack cancel <stack> ends a run in progress with the reason cancelled; a rollback in progress is refused.
- Update by hand: qhost stack updates <stack> --refresh and --changelog look for versions and read the notes; qhost stack update <stack> --agent --yes runs the update with sudo or an update.run grant; qhost stack rollback <stack> <run> needs --keep-data or --restore-data, and --restore-data loses the data written since the update.
- The runs of one deploy service run one after another; a run waits for the run before and for the host to calm down, at most 15 minutes.
- After a run or rollback that succeeded, the fixed Git tag qhost/<host>/<stack>/<run> is set and pushed; a refused tag gives the finding tag-rejected.
- qhost stack update, rollback, promote and source move exit with 4 when the run ended not-ready.

Examples:
- qhost stack runs shop
- qhost stack log <run>

The complete text is in the manual: man qhost.`

const overviewShort = `qhost is a platform of modules for a Linux host. It runs as a service and manages the host through modules: host administration, and the deployment of its Docker stacks from a stacks repository, which keeps them rolled out and up to date.

Two ways to install it: install.sh sets up a Linux host as root with the service, install-user.sh a control station of your own for one user without root on macOS, Linux and WSL. The manual names both commands.

More help:
- qhost --help: all commands and help topics
- qhost <command> --help: one command
- qhost help <topic>: one help topic
- qhost agent-guide: the guide for agents of this version, as a SKILL.md

Example:
- qhost help runs

The complete text is in the manual: man qhost.`
