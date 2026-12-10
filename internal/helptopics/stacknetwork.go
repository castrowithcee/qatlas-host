package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(85, helptopics.Topic{Name: "stack-network", Short: "The own network of a stack with the reverse proxy: joining a service, showing, ending, taking over from the compose file", Text: stackNetworkShort, Full: stackNetworkTopic})
}

const stackNetworkShort = `A stack can join one of its services to a network of its own, qhost-proxy-<stack>, that it shares with the reverse proxy and with no other stack. Your compose file is not changed.

- qhost keeps the join as a compose file in the state of the deploy service and gives it to docker compose at every call, so the join survives update, rollback and redeploy. The service gets the alias <service>.<stack>.qhost in the network, by which the proxy reaches it, so equal service names in two stacks stay apart.
- The reverse proxy (the recipe Traefik or Caddy) joins only the networks of the stacks a route leads to: qhost route add makes it join through a compose.override.yaml of its stack, qhost route remove lets it leave again. Both the join of the service and the proxy's take effect at the next rollout of each stack.
- qhost stack network join <stack> <service> sets it, show reads it, leave ends it, adopt keeps a join from your compose file as qhost's file too.
- join takes effect at the next rollout of the stack; qhost stack deploy <stack> starts one. leave ends the join at once: it disconnects the stack's containers from the network and removes it.
- A service with network_mode host, service: or container: has no network of its own and is refused.
- qhost stack check and qhost doctor warn when a running container of the joined service is not in the network, for example after a docker compose up by hand; qhost stack deploy <stack> fixes it.

Example:
- sudo qhost stack network join shop web

The complete text is in the manual: man qhost.`

const stackNetworkTopic = `A reverse proxy reaches an app best over a network that only the two share. qhost gives each stack such a network on request: qhost-proxy-<stack>. It connects the reverse proxy and one service of this stack, and no other stack, so stacks stay isolated from each other. The service takes the alias <service>.<stack>.qhost in that network and the proxy uses it as the address of a route, so two stacks with a service of the same name never get mixed up. The proxy is no member of the network by this command: when a route leads to the stack (qhost route add), qhost lets the proxy join the network through a file named compose.override.yaml in the stack of the proxy, which it writes and removes itself, and never touches a file of that name it did not write. The proxy's join takes effect at its next rollout, the service's at the rollout of its own stack, so a route works once both have been rolled out.

The join is a compose file that the deploy service keeps in its own state directory, below networks/<source>/<stack>.yml of the instance, outside the stacks repository. It names the service, lists the networks the service has already (default is kept explicitly when the service has no network of its own) and adds the external network. The compose files of your stack are never changed by qhost. docker compose gets the file as its last file at every call: rollout, update, rollback, the stack check and the backup. The deploy service creates the network before the stack starts when it is missing, because Compose does not create an external network. With no join, nothing changes for a stack: no file, no network, and the same arguments for docker compose.

qhost stack network join <stack> <service> sets the join and replaces the join of another service. qhost stack network show <stack> reads it: none, qhost file (the file of the deploy service) or in the compose file. qhost stack network leave <stack> ends the join at once: it removes the file, disconnects the running containers of this stack from the network (docker network disconnect, never containers of other stacks) and then removes the network, because Docker refuses to remove a network that still has containers. A foreign container, usually the proxy, that is still connected keeps the network, and the command names it and the docker command that removes the network later. If a network is left over without a join, leave cleans it up too. leave prints the lines that put the join into your compose file, so you can keep it there. qhost stack network adopt <stack> [service] writes qhost's file for a join your compose file already holds; you then remove those lines from the compose file yourself, and the join stays as qhost's file from the next rollout on.

Where your compose file joins the network qhost-proxy-<stack> itself, qhost passes no file and shows the state in the compose file. The two ways never join twice. A qhost file whose service is gone or cannot join any more is not passed and is shown as a problem.

Services with network_mode host share the network of the host, and services with network_mode service: or container: share the network of another container. They have no network of their own to put into the shared network and are refused with the reason. Publish the port of a host-mode service on 127.0.0.1 and let the proxy use that port, or join the service whose network the other shares.

join, leave and adopt change only the file and the network, and need sudo. join and adopt take effect when the stack is next rolled out, by a deploy, an update or a rollback; they start no run, so nothing running is touched, and qhost stack deploy <stack> rolls the stack out now. leave differs because the network cannot go while containers use it: it takes effect for the running containers at once, and docker compose no longer gets the file at the next rollout. The file survives a rollback, because it lies outside the working copy that the rollback resets. qhost stack check and qhost doctor warn, without changing anything, when a running container of the joined service is not connected to the network, when the network is missing, or when the file cannot be used (a problem). The usual cause is a docker compose up by hand without qhost's file; qhost stack deploy <stack> recreates the container with the join. A stack without a join is not asked about at all. In the terminal interface the Network panel of the stack detail shows the join, and its keys join a service, end the join and take over a join of the compose file, each after a question and through sudo where needed, with an offer to roll the stack out after a join.`
