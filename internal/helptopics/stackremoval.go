package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(95, helptopics.Topic{Name: "stack-removal", Short: "Removing a stack for good: what goes, what stays, and how an interrupted removal goes on", Text: stackRemovalShort, Full: stackRemovalTopic})
}

const stackRemovalShort = `sudo qhost stack remove <stack> deletes a stack and everything that belongs to it. This cannot be undone: the backups qhost made before updates go too.

- Removed: containers, the volumes and networks Compose made for the stack, its folder with data and secrets.env, its settings file, routes, webhooks, grants, dumps, and update.promote_source of other stacks that names it.
- Kept: the runs with their logs, the Git history, the states on backup targets, images, external volumes, and host paths outside of the folder.
- The plan comes first; qhost stack remove <stack> --plan shows only that. You confirm by typing the name of the stack, or with --confirm-stack.
- Ports stay open in the firewall unless you confirm each one, or name it with --close-port.
- If it stops half way, the parts that are not done are named, and the same command goes on.
- Only stacks of the system engine can be removed. Agents cannot propose it.

Example:
- sudo qhost stack remove shop

The complete text is in the manual: man qhost.`

const stackRemovalTopic = `sudo qhost stack remove <stack> deletes a stack and everything that belongs to it. Nothing brings it back: the data, the volumes and the backups qhost made before updates are deleted. Make an export or a regular backup first if you may need the data again. A stack that disappears from the repository by a commit is only marked as removed, and its containers, volumes and data stay; the same command then removes what is left.

The plan:
- The command first shows everything it will remove, the uncommitted changes that are lost, and everything that stays. qhost stack remove <stack> --plan shows only that and changes nothing; it needs no sudo for an administrator in the group qhost. With --output json it is one object with the lists; blocked names what keeps the stack from being removed, and firewall_ports names the open ports with closable.
- The removal does exactly that plan. If something of the stack changed since, such as a new file, a container or a grant, it is refused and shows the new plan when you run it again. --fingerprint <fingerprint> binds the command to a plan you reviewed with --plan before.

Confirming:
- At a terminal you type the name of the stack. Then the command asks for each port that could be closed.
- Without a terminal, --confirm-stack <stack> repeats the name. --yes is not enough.
- No grant covers the removal and no proposal carries it: only a person with sudo can run it.

Removed:
- The containers of the Compose project with their anonymous volumes, and the volumes and networks Compose made for the project. Containers are stopped with their own stop signal and time first.
- The folder of the stack with all its data, secrets.env and an old qhost.yaml, and the settings file. One commit deletes these paths and nothing else, and is pushed. A source without a remote gets the commit on its branch.
- The network with the reverse proxy (see qhost help stack-network), the backups before updates, the dumps of its databases and the grants on the stack.
- update.promote_source in the settings of every other stack that names this one, with a commit per stack.
- The routes to the stack (as with qhost route remove) and its webhooks (as with qhost hook remove).
- Ports: a port the stack published and the firewall has open for everyone stays open unless you confirm it, or name it with --close-port <port>/<tcp|udp>. A port that another stack publishes too, of any engine, is never closed.

Kept:
- The runs with their logs, the action log and the entry of the stack as removed.
- The Git history with its tags. A secret that was ever committed stays in it.
- The states on the backup targets of the host, until their retention removes them, and the images.
- External volumes and networks, volumes and networks that containers of others use, and host paths outside of the folder that the stack mounts. When the compose files are gone already, the history of the repository tells which volumes were external; if it does not tell, the volumes stay and are named.
- When the stack is the root of its source, .git, .qatlas and the binding: the source stays bound and empty.

It refuses before anything is removed when:
- a run, a backup or other work on the stack is under way, or the databases are being dumped for the backup. While a stack is removed, nothing starts for it.
- something is mounted in the folder of the stack. Links in the folder are deleted, never followed.
- the folder holds a Git repository of its own, or a root stack has subfolders with a compose file.
- containers with the project name of the stack run from another folder, or another source has a stack of the same name.
- the stack cannot be read, a merge is open in the working copy, or the commit cannot be pushed.
- a recipe leads the stack, such as the reverse proxy: remove the recipe first with sudo qhost software remove, then the data it leaves with this command.
- the stack belongs to a rootless engine.

If it does not finish:
- The commit is pushed before anything is deleted, so a push that fails leaves the host as it was. After that every part that failed is named, the exit code is 1 and the command never reports the stack as removed.
- Run the same command again: it plans what is left and goes on, also after a restart of the service and when the folder or the containers are gone already. Until the end the deploy service keeps a record of the removal in its state folder under removals/.
- The network with the reverse proxy can only go once the proxy has left it, which its next rollout does after the route is gone. The command waits for that for some minutes.`
