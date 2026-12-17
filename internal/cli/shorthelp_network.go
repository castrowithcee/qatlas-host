package cli

// networkShortHelp holds the short form of 'qhost stack network' and its commands.
var networkShortHelp = map[string]string{
	"stack network": `network joins services of a stack to a network of its own, qhost-proxy-<stack>, that they share with the reverse proxy and with no other stack.

- The join is a compose file the deploy service keeps in its own state, outside the stacks repository. Your compose files are never changed.
- Docker compose gets the file at every call, so the join survives update, rollback and redeploy.
- A change takes effect at the next rollout of the stack. These commands start none: 'qhost stack deploy <stack>' does.
- If your compose file already joins the network, qhost passes no file; 'adopt' keeps that join as qhost's file too.

Example:
  qhost stack network show shop`,

	"stack network join": `join makes a service of the stack join the network qhost-proxy-<stack> by qhost's own file.

- The joins of other services of the stack stay, so several services can answer for their own domains. Repeating it changes nothing.
- A service with network_mode host, service: or container: has no network of its own to share and is refused, with the reason.
- It takes effect at the next rollout ('qhost stack deploy <stack>'). Nothing running is touched before.
- Admins: the file is in the state of the deploy service under networks/, and docker compose gets it as its last file; the network is created before the stack starts.
- Run it with sudo.

Example:
  sudo qhost stack network join shop web`,

	"stack network show": `show says where the join of a stack to its proxy network is held.

- none: no join. qhost file: the file of the deploy service. in the compose file: your compose files join the network themselves and qhost passes no file.
- It shows the network, the services and, for a qhost file, its path and the lines that put the join into your compose file.
- A service of the qhost file that is gone or cannot join any more is reported as a problem and does nothing; the other services still join.
- It needs no sudo for an administrator of the group qhost.

Example:
  qhost stack network show shop`,

	"stack network leave": `leave ends every join of a stack: it removes qhost's file and then the network qhost-proxy-<stack>. With a service it ends only that service's join.

- With a service, the other services stay joined and the network stays; the service leaves it at the next rollout. The output names the routes that lead to it and stop answering.

- The network stays while a container, usually the proxy, is connected to it; the command says how to remove it then.
- It prints the lines that put the join into your compose file, to keep the join there.
- A join held by your compose files is not touched: remove its lines yourself.
- Without a service it ends at once; with one it takes effect at the next rollout. Repeating it changes nothing. Run it with sudo.

Example:
  sudo qhost stack network leave shop
  sudo qhost stack network leave shop api`,

	"stack network adopt": `adopt keeps a join your compose file already holds as qhost's file too.

- Afterwards remove those lines from your compose file yourself: qhost never changes it. The join then stays as qhost's file from the next rollout on.
- Name the service when several services of your compose files join the network.
- A stack whose compose files hold no join is refused. Run it with sudo.

Example:
  sudo qhost stack network adopt shop web`,
}
