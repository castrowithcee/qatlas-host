package controlcli

import "github.com/castrowithcee/qatlas-host/internal/control"

// ShortHelp is the short form of the commands of a control station, keyed by their path in 'qhost'.
var ShortHelp = map[string]string{
	"control hosts": `hosts shows each host this host is coupled to: its state (reachable, unreachable with the reason, or not checked yet), version, CPU, memory and disk of / in percent, and the time of the latest query. Alerts lists the processes the host ended for lack of memory in the last 24 hours with time, program and service, or none, and shows not available for a host that does not answer the question. Last backup shows off, none yet, or the time of the last run with ok, failed or incomplete (and too old when it is overdue). Open updates shows the number, how many are security updates and whether a restart is needed, or unsupported. Both and stacks show not available for a host that does not answer. Backup keys shows how many keys of its backup targets are kept here and which are open, or off. Stacks shows how many exist and fail.

- While the purpose area control is on, the host service logs in to each host over SSH every 5 minutes and sends the fixed read questions only. With the area off it asks nobody.
- --refresh asks the hosts now and waits up to 30 seconds.
- key_swap is open for a host that does not hold the current key of this host yet; the host service moves it at its next contact.
- group is the group of the host on this control station. Rows are ordered by group, hosts without one last. --group <name> shows one group; --group "" shows the hosts without a group.
- The host key must match the pairing; a changed key stops the query before anything is sent.
- relay names the way over qrelay, route the way used last (direct or relay).

Examples:
  qhost control hosts --refresh --output json
  qhost control hosts --group Family`,

	"control stacks": `stacks lists the stacks of a host this host is coupled to, as the latest query showed them: name, engine (system or rootless:<user>), state, the versions of the image variables, the update within the update rule that the last check found, result and time of the last run, and as direct the actions this station may run on the stack without an approval.

- State is running, pending, failing, blocked, stopped, paused, busy, removed or not-deployed. No path, address, log or error text is shown.
- A host that does not answer the question, as one of an earlier release, shows not available and stays reachable.
- A deploy service of a user who is no administrator of that host answers only after an administrator there allows it.
- --host is the name qhost control hosts shows. --refresh asks the host now.

Example:
  qhost control stacks --host 198.51.100.7 --output json`,

	"control backup-keys": `backup-keys shows in plain text the keys of the backup targets that this host keeps of its coupled hosts, so that the backups can still be read when such a host is lost. Hosts that are no longer coupled and targets that are gone there are shown as well.

- --host shows one host, named as qhost control hosts names it or did when the key was kept.
- If a target had several keys, the newest stands first. Neither the address of a repository nor the access to it is kept.
- A key is kept only when the invitation of the other host allowed it; backup_keys of qhost control hosts shows which are.
- The action log records that the keys were shown, never a key. An agent cannot run it.

Example:
  sudo qhost control backup-keys --host 203.0.113.7`,

	"control group": `group sorts the hosts this host is coupled to into named groups, for example by owner. A group only orders the list on this control station: it is never sent to a host, shows nowhere else and grants no right. A group exists as long as a host belongs to it.

- set puts hosts into a group, clear takes them out, rename gives a group a new name; all need root and change nothing on a host, so they ask for no confirmation.
- Hosts are named as the column name of qhost control hosts shows them.
- The action log records the change as control.group, without host or group name.

Examples:
  sudo qhost control group set Family --host 203.0.113.7 --host 203.0.113.8
  sudo qhost control group rename Family Friends
  sudo qhost control group clear --host 203.0.113.7`,

	"control group set": `set puts each host named with --host into the group; a group that does not exist is made, and a host in another group moves. The name has 1 to 40 characters, none a control character; space at its ends is cut. If a host is not coupled, nothing changes.

Example:
  sudo qhost control group set Family --host 203.0.113.7 --host 203.0.113.8`,

	"control group clear": `clear takes each host named with --host out of its group. A group without a host is gone.

Example:
  sudo qhost control group clear --host 203.0.113.7`,

	"control group rename": `rename gives the group <old> the name <new> for all its hosts. It is refused if no host belongs to <old> or if another group already has the name <new>.

Example:
  sudo qhost control group rename Family Friends`,

	"control route": `route changes how this control station reaches a coupled host: directly at its address, over qrelay, or both. qrelay connects machines that cannot reach each other, such as a host behind a home router.

- With both ways the direct one is tried first, for 5 seconds, then qrelay. A direct way that failed is left out for 10 minutes, unless qrelay fails as well.
- The host key is checked on each way. A wrong one, or a refused login, ends the connection without a try of the other way.
- Nothing is sent to the host. The action log records the change as control.route, without host or way.
- Where the client of qrelay runs as a service of the system, the user of the control station needs the group qrelay-users and an assigned right (sudo qrelay right assign). For the host service that is the user qhost, and it needs a restart after joining the group.
- An agent cannot run it.

Examples:
  sudo qhost control route set --host 203.0.113.7 --relay-person Ada --relay-machine tower
  sudo qhost control route clear --host 203.0.113.7`,

	"control route set": `set changes the ways its flags name and leaves the rest. --relay-person, --relay-machine and --relay-service (ssh without it) are the names that qrelay right list shows. --address is the direct way, with the SSH port unless it is 22. --relay-only takes the direct way away; use it when the address leads to another machine from here, such as a private one.

- A host without an address is named after its machine and person in qrelay, so its name may change; the output shows it.

Examples:
  sudo qhost control route set --host 192.0.2.7 --relay-person Ada --relay-machine tower --relay-only
  sudo qhost control route set --host "tower (Ada)" --address host.example.org:2222`,

	"control route clear": `clear takes the way over qrelay away, so that the host is reached directly only. It is refused for a host without a direct address.

Example:
  sudo qhost control route clear --host 203.0.113.7`,

	"control redeem": `redeem couples this host to the host that made a token. Paste the token at the prompt (not shown), or pipe it in with --stdin; it is never an argument. The host service checks the form and the end of the token, then connects with the single-use key of the token as the account of its role (qhost-control or qhost-control-propose) and accepts only the host key named in the token. If the key differs, nothing is sent and both fingerprints are shown. Otherwise it sends the public key of this host and a second one for the backup keys, and only when the other host registered it, it keeps the pairing (address, port, host key, id, role, time; no secret).

Without root: where the host service is not a control station, or there is none, redeem makes your own control station in ~/.qatlas/qhost/control. It asks for a passphrase twice at the terminal, shows the recovery key once on standard error and keeps its keys, hosts and backup keys in a vault there.

- The token works once and for a short time; make a new one on the other host.
- If no clear answer arrives after the key was sent, the other host may be paired: check it with qhost control list there.
- keeps_backup_keys in the result says whether this host keeps the keys of the backup targets of the other host.
- The action log records the result with the id. An agent cannot run it.
- --relay-person and --relay-machine couple a host over qrelay; --relay-only leaves out the address in the token.

Examples:
  sudo qhost control redeem
  sudo qhost control redeem --relay-person Ada --relay-machine tower --relay-only`,

	"control device": `device brings a new device, on a server or on your own computer, to the hosts of a control station that is coupled already, without a token for each host.

1. qhost control device request on the new device prints a text with its name and its public keys.
2. qhost control device propose on the coupled control station takes that text, asks each host to admit the device and prints the list of the hosts.
3. qhost control device import on the new device takes the list. Each host waits there until its administrator applies the proposal.

- Every device keeps its own key. No private key, no kept backup key and no permission goes along; each host decides itself.
- The steps can be repeated: nothing is proposed twice, and a host that is coupled already is never changed.
- Neither text is a secret, but compare the names and fingerprints before you confirm. An agent cannot run any of it.

Examples:
  qhost control device request laptop
  sudo qhost control device propose --role propose --confirm
  qhost control device import --confirm`,

	"control device request": `request prints the text of this control station as a new device: its name, its public SSH key and the public key for the backup keys of the hosts. Run it on the new device. The name has 1 to 32 lowercase letters, digits and dashes and becomes its id on each host. The keys are made on first use, and your own control station as well; no host is contacted.

- The text goes to standard output and holds no secret; name and fingerprint go to standard error. Take it to qhost control device propose.
- After qhost control rekey make a new text, since the hosts would admit a key this device no longer has.
- It needs sudo where the host service is the control station. An agent cannot run it.

Examples:
  qhost control device request laptop
  sudo qhost control device request backup-desk > device.txt`,

	"control device propose": `propose takes the text of a new device, shows its name and key fingerprint and asks each coupled host how it stands there. With --confirm it proposes the device once to every host that has no proposal for it yet and prints the list for the device; without it stops there (exit code 2). Run it on the control station that is coupled already.

- Nothing changes on a host until an administrator there applies the proposal, which grants access to the device.
- --role is read or propose. --group limits it to one group. --reason says why.
- A host with the role read or an earlier release needs a token for the device; an unreachable one gets the proposal with the next run. next_step says so.
- Run it again to read the states anew and to print the list again; nothing is sent twice. A rejected proposal is not sent again.
- The text is pasted at the terminal or read with --stdin. It needs the purpose area control (sudo qhost area on control). An agent cannot run it.

Examples:
  sudo qhost control device propose --role propose
  sudo qhost control device propose --role read --stdin --confirm < device.txt > hosts.txt`,

	"control device import": `import takes the list of qhost control device propose on the new device and shows what it adds. With --confirm it keeps the new hosts with their groups and asks every host; without it stops there (exit code 2).

- The host key must be the one in the list, or nothing is sent.
- outcome is new, updated, kept (already here, unchanged), conflict (another host is coupled at this address) or skipped (rejected, or to be coupled with a token).
- state is admitted once the host accepted a login. Before that it is what the coupled control station last read there, such as open or rejected; propose again there and import the new list for the present state.
- A waiting host is asked with the others and is coupled like any other from its first login on; qhost control hosts shows it.
- Only the device whose key the list names takes it. It needs sudo where the host service is the control station. An agent cannot run it.

Examples:
  qhost control device import
  qhost control device import --stdin --confirm < hosts.txt`,

	"control rekey": `rekey makes a new SSH key for this host as a control station, saves it first and keeps the old one. It then logs in to each coupled host with the old key, checks the host key against the pairing and sends only the public half of the new key. The host puts the new key in place of the old one in the line of this station; this host confirms with a login with the new key.

- A host that is not reached or does not confirm stays open and keeps accepting the old key until it is moved: at its next contact while the purpose area control is on, or by the next rekey.
- The output names each host with its result, the reason and the next step.
- An old key is deleted once no host holds it. Both sides log the swap with the id of the station, never a key.
- Without --confirm it shows what it will do and changes nothing (exit code 2).
- Lost key or someone else may have it: rekey does not help, since whoever has the old key could swap it too. On each host remove the station with sudo qhost control remove <id>, make a new token there with sudo qhost control invite and redeem it here.

Example:
  sudo qhost control rekey --confirm`,

	"control propose": `propose sends a proposal from this host, as a control station, to a host it is coupled to: updates installs updates or refreshes the package list, recipe installs or sets up a software recipe, restart-service restarts one service, and restart-stack, update-stack and deploy-stack act on one stack. profile proposes a profile to one or more hosts. restart-container and check-stack only run directly. Restarting the host itself cannot be proposed.

- Nothing changes on that host until an administrator there applies the proposal; restart-service, updates, recipe, restart-stack and update-stack run directly where that host permits it.
- If no clear answer comes back, the proposal may have arrived: look with qhost control proposals before you send it again.
- --reason says why, in at most 500 characters.
- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control), a pairing with the role propose, and no sudo for administrators.

Example:
  qhost control propose updates --host 198.51.100.7`,

	"control propose profile": `profile proposes a profile for a layer (base, role or deviation) to coupled hosts, named with --host (repeatable) or --group. It comes from one place: --shipped <name> brings one of qhost, --source-file <path> a file of the profile source of this host, --file <path> a file, or standard input with -. Your own control station has no profile source.

- The profile is checked first. One that does not fit, or holds a password or a control character, is sent nowhere. Whether a host has a recipe it names is decided there.
- Without --confirm it shows the profile, asks each host whether it takes one and stops (exit code 2). With --confirm each host that does gets one proposal.
- state is submitted (with the id), refused, read-only, too-old, format-too-new, not-reached or unclear, and next_step says what to do. No host holds up another, and the exit code is 1 when one did not get it.
- Nothing is sent again by itself. Running it again sends a new proposal to every host named, so name only the missing ones. After unclear look with qhost control proposals first.
- A host learns the layer, the text and the reason, not where the profile is from or who else gets it.
- It needs the purpose area control and pairings with the role propose, and no sudo for administrators. An agent cannot run it.

Examples:
  qhost control propose profile role --shipped web-host-caddy --host 198.51.100.7
  qhost control propose profile base --file base.yaml --group Family --reason "new baseline" --confirm`,

	"control propose updates": `updates installs all updates that are available on a coupled host when the change runs; --security installs the security updates only and --refresh only loads the package list. It never restarts the host; the output says when a restart is needed. It first says what that host permits this station and whether the updates run directly or become a proposal.

- Direct only where an administrator there permits it (sudo qhost control permission add), with --confirm, with sudo here (not for your own control station) and never with --agent.
- Where a proposal is announced, nothing runs directly, and nothing changes there until an administrator applies it. --as-proposal always sends one.
- --security has no proposal: a host takes one only with package names, so without a direct run nothing is sent.
- A direct order is followed for up to 15 minutes and never sent again by itself; qhost control order asks later.
- If no clear answer comes back, the proposal may have arrived: look with qhost control proposals before you send it again.
- --reason says why, in at most 500 characters.
- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control), a pairing with the role propose, and no sudo for administrators.

Example:
  qhost control propose updates --host 198.51.100.7 --reason "monthly maintenance"`,

	"control propose recipe": `recipe installs a software recipe on a coupled host, or with --configure sets up the installed one, with settings as key=value. It first says what that host permits this station and whether the change runs directly or becomes a proposal.

- A setting that is not named takes its default, also with --configure; only a configure that names all of them runs directly.
- Secret settings, options and a recipe that needs or makes a secret are refused here. An unknown recipe is proposed without settings.
- Direct only where permitted there (sudo qhost control permission add), with --confirm, with sudo here (not for your own control station), never with --agent. Docker and recipes for bans or a VPN are always a proposal.
- It opens no port and names the ports the software needs. A file changed by hand is never replaced.
- A direct order is followed for up to 15 minutes; qhost control order asks later. A lost answer: look with qhost control proposals.
- --reason says why; --as-proposal always sends a proposal.
- --host is a name of qhost control hosts; it needs sudo qhost area on control and a pairing with the role propose.

Examples:
  qhost control propose recipe restic --host 198.51.100.7
  qhost control propose recipe traefik acme-email=admin@example.com --host 198.51.100.7`,

	"control propose restart-service": `restart-service restarts one service on a coupled host, named by its full unit name. It does not restart the host. It first says what that host permits this station and whether the restart runs directly or becomes a proposal.

- Direct only where an administrator there permits it (sudo qhost control permission add), with --confirm, with sudo here (not for your own control station) and never with --agent. Where the host needs an approval after all, a proposal is made and the output says so.
- Where a proposal is announced, nothing runs directly. --as-proposal always sends one.
- A direct order is followed for up to 2 minutes and never sent again by itself; qhost control order asks later.
- If no clear answer comes back, a proposal may have arrived: look with qhost control proposals before you send it again.
- --reason says why, in at most 500 characters; a direct run has none.
- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control), a pairing with the role propose.

Examples:
  qhost control propose restart-service nginx.service --host 198.51.100.7
  sudo qhost control propose restart-service nginx.service --host 198.51.100.7 --confirm`,

	"control propose restart-stack": `restart-stack <stack> restarts the containers of one stack. It first says whether it runs directly on the coupled host or becomes a proposal.

- Direct only where an administrator there permits it (sudo qhost grant add --station, or the group stacks of qhost control permission add), with --confirm, with sudo here (not for your own control station) and never with --agent.
- Where a proposal is announced, nothing runs directly, and nothing changes there until an administrator applies it. --as-proposal always sends one, --direct-only never.
- A direct order is sent once and never turned into a proposal; qhost control order asks later.
- --engine is system or rootless:<user>. Without it the system engine is meant when it has the stack or no engine has it; if the stack lies in other engines, the command stops and names them.
- --reason says why, in at most 500 characters; a direct run has none.
- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control) and a pairing with the role propose.

Examples:
  qhost control propose restart-stack web --host 198.51.100.7
  sudo qhost control propose restart-stack web --host 198.51.100.7 --confirm`,

	"control propose restart-container": `restart-container <stack> [container] restarts one container of a stack on a coupled host. Without a container it names those that host gives.

- It runs directly or not at all: there is no proposal. An administrator there permits it first (sudo qhost grant add --station, or the group stacks of qhost control permission add).
- It needs --confirm, with sudo here (not for your own control station), and never runs with --agent.
- A direct order is sent once; qhost control order asks later.
- --engine is system or rootless:<user>.
- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control) and a pairing with the role propose.

Example:
  sudo qhost control propose restart-container web web-app-1 --host 198.51.100.7 --confirm`,

	"control propose update-stack": `update-stack <stack> updates one stack to the version its update rule allows and the last check found; qhost control stacks shows it as update. It first says whether it runs directly on the coupled host or becomes a proposal.

- Direct only where an administrator there permits it (sudo qhost grant add --station, or the group stacks of qhost control permission add), with --confirm, with sudo here (not for your own control station) and never with --agent.
- Where a proposal is announced, nothing runs directly, and nothing changes there until an administrator applies it. --as-proposal always sends one, --direct-only never.
- A direct order is sent once and never turned into a proposal; qhost control order asks later.
- --engine is system or rootless:<user>. Without it the system engine is meant when it has the stack or no engine has it; if the stack lies in other engines, the command stops and names them.
- --reason says why, in at most 500 characters; a direct run has none.
- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control) and a pairing with the role propose.

Examples:
  qhost control propose update-stack web --host 198.51.100.7
  sudo qhost control propose update-stack web --host 198.51.100.7 --confirm`,

	"control propose check-stack": `check-stack <stack> makes the coupled host check the registries for a stack again, without the wait between two checks.

- It runs directly or not at all: there is no proposal. An administrator there permits it first (sudo qhost grant add --station, or the group stacks of qhost control permission add).
- It needs --confirm, with sudo here (not for your own control station), and never runs with --agent.
- A direct order is sent once; qhost control order asks later.
- --engine is system or rootless:<user>.
- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control) and a pairing with the role propose.

Example:
  sudo qhost control propose check-stack web --host 198.51.100.7 --confirm`,

	"control propose deploy-stack": `deploy-stack <stack> proposes on a coupled host to do this when the proposal is applied: it deploys one stack from its source as it is.

- Nothing changes on that host until an administrator there applies the proposal; it then runs only if the stack is still as proposed.
- --engine is system or rootless:<user>. Without it the system engine is meant when it has the stack or no engine has it; if the stack lies in other engines, the command stops and names them.
- If no clear answer comes back, the proposal may have arrived: look with qhost control proposals before you send it again.
- A host of an earlier release takes no such proposal; the command says so, and nothing was sent.
- --reason says why, in at most 500 characters.
- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control), a pairing with the role propose, and no sudo for administrators.

Example:
  qhost control propose deploy-stack web --host 198.51.100.7 --engine system`,

	"control proposals": `proposals lists the proposals this host sent to a coupled host, for the host and for its stacks together, the newest first, with their state: open, approving, applied, failed, rejected with the reason in message, withdrawn, expired, or unknown for a state this version does not know. Why a change failed is shown on that host only.

- For a profile, args is the layer, and once approved outcome is aligned, partly-aligned with the number of open_differences, or no-result while that host told no numbers.
- For a proposal for a stack, action is stack.restart, stack.update or stack.deploy and engine and stack name the stack.
- A host of an earlier release has no proposals for stacks: the list says they are not available and stays complete for the host.
- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control), a pairing with the role propose, and no sudo for administrators.
- The list always comes from that host; nothing of it is kept here.

Example:
  qhost control proposals --host 198.51.100.7 --output json`,

	"control allowed": `allowed shows which groups of actions a coupled host permits this host to run without an approval, with their actions and last day, and station_key, the fingerprint of the key that host holds of this station.

- stacks shows what is permitted on single stacks, by engine. An administrator there gives a group with sudo qhost control permission add, or a single stack with sudo qhost grant add --station, naming the fingerprint with --key.
- permitted is some, none when every action needs an approval, or unknown when the host does not answer; station_key is shown in each case.
- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control) and a pairing with the role propose.

Example:
  qhost control allowed --host 198.51.100.7`,

	"control order": `order [number] lists the latest direct actions this host ran on a coupled host, or shows how one of them stands: running, done, failed or unclear. It never sends it again.

- reason is changed-by-hand or refused when nothing was changed for that reason, and nothing-to-do; everything else about a failure is shown on that host only.
- ports are those the software needs open, which no order opens. restart_needed says that the host needs a restart.
- --engine names the engine of an order for a stack; without it the list of that host says it.
- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control) and a pairing with the role propose.

Examples:
  qhost control order --host 198.51.100.7
  qhost control order 0123456789abcdef0123456789abcdef --host 198.51.100.7`,

	"control withdraw": `withdraw closes an open proposal this host sent to a coupled host; qhost control proposals shows the ids. An id that starts with h- goes to the host, one that starts with p- to the deploy service of the engine the list names; one the list does not show is refused. A proposal that is decided already stays as it is.

- --host is the name qhost control hosts shows. It needs the purpose area control (sudo qhost area on control), a pairing with the role propose, and no sudo for administrators.
- If no clear answer comes back, look with qhost control proposals.

Example:
  qhost control withdraw h-0123456789abcdef --host 198.51.100.7`,

	"control handover": `handover leads the move of a stack from one coupled host (source) to another (target). The target makes a key for this one move, the source encrypts the stack for it, and this host passes the archive on through its memory without being able to read it. An administrator approves three steps: the export on the source, the import on the target and the removal from the source.

- preview compares several stacks with the target, start begins, continue does the next step, show tells how it stands, cancel ends it.
- After a failure, a rejection or an expiry the source starts the stack again, never while it may run on the target.
- Both hosts need the role propose for this host. It keeps nothing itself: id, hosts and engines are enough to go on.
- Compare the fingerprint of the key and the checksum of the archive on both hosts before you approve: qhost stack handover list. More: qhost help stack-move.

Examples:
  qhost control handover start shop --from 198.51.100.7 --to 203.0.113.7
  qhost control handover continue --id <id> --from 198.51.100.7 --to 203.0.113.7 --wait 2h`,

	"control handover preview": `preview changes nothing. It names what the move check of --from blocks for each stack and compares the whole selection with the free space, memory, cores, published ports, engines and stack names of --to. possible-conflict is a hint and stops nothing; what is not known is named as unknown.
- Both hosts need the role propose and qhost ` + control.StationMovePreviewSince + ` or newer; a host that cannot take part is named with the reason.
- More: qhost help stack-move.

Example:
  qhost control handover preview shop blog --from 198.51.100.7 --to 203.0.113.7`,

	"control handover start": `start has the host --to make a key for the move and proposes the export of the stack to the host --from. Nothing changes until an administrator there approves; then the stack stops and stays stopped until the handover ends. The output names the id, standard error the command that goes on.

- --engine is the engine on the source (system or rootless:<user>), --to-engine the one on the target, by default the same. A stack never changes the kind of its engine.
- It expires after 48 hours. A host of an earlier release takes no handover; the command says so.

Example:
  qhost control handover start shop --from 198.51.100.7 --to 203.0.113.7`,

	"control handover continue": `continue does the one step the states of both hosts allow: start or resume the transfer, propose the import, hand the receipt of the target to the source and propose the removal, or end a failed handover, the target first. Where a proposal waits for an administrator it only says so. It can be repeated at any time.

- The host service transfers in the background; a second call starts no second transfer. With your own control station the transfer runs as long as the command runs.
- --wait 30m goes on with every step until an approval is missing, the handover is over or the time is up, with the progress on standard error.
- It fails when a host does not answer, a step is refused, or the handover ended without moving the stack.

Example:
  qhost control handover continue --id <id> --from 198.51.100.7 --to 203.0.113.7 --wait 2h`,

	"control handover show": `show asks both hosts and changes nothing: the state on both sides, what is next and on which host, the progress, the fingerprint of the key and the checksum of the archive. next is approve, wait, transfer, propose-import, propose-removal, end, retry, cancel, decide or done.

Example:
  qhost control handover show --id <id> --from 198.51.100.7 --to 203.0.113.7 --output json`,

	"control handover cancel": `cancel ends a handover on the target first and then on the source, which deletes the archive and starts the stack again when it ran before. The source is left as it is when the import runs or succeeded, or when the target does not answer and may have the whole archive: the stack would run on both hosts. It can be repeated.

Example:
  qhost control handover cancel --id <id> --from 198.51.100.7 --to 203.0.113.7`,

	"control move": `move leads several stacks from one coupled host (source) to another (target), each with a handover of its own, strictly one after the other. An administrator approves the export, the import and the removal of each stack on the host concerned, and the move goes on by itself.

- When a stack fails or a proposal is rejected, the source starts it again and the next one begins. A host that does not answer is no failure: the move waits.
- The host service goes on in the background, also after a restart. Your own control station has no service: there the move goes on only while start or continue runs.
- start begins, list and show tell how it stands, continue goes on, cancel ends it. qhost control handover preview compares the stacks with the target first.

Examples:
  qhost control move start shop blog wiki --from 198.51.100.7 --to 203.0.113.7
  qhost control move show <id>`,

	"control move start": `start keeps the move of up to 30 stacks, in the order given, and begins with the first. Nothing changes on a host until an administrator there approves. The output names the id.

- Both hosts need the role propose and qhost ` + control.StationMovePreviewSince + ` or newer, and must answer now. A finding of the preview does not stop it; a stack that the move check of the source blocks stays there.
- --engine is the engine on the source (system or rootless:<user>), --to-engine the one on the target, by default the same.
- --wait 2h follows the move. Your own control station follows it to the end without it.

Example:
  qhost control move start shop blog wiki --from 198.51.100.7 --to 203.0.113.7`,

	"control move list": `list shows the last 20 moves, the newest first, with their state (running, cancelling or done) and how many stacks moved, stay on the source, need the decision of an administrator or are open. It asks no host.

Example:
  qhost control move list --output json`,

	"control move show": `show tells how a move stands and asks no host. step says what each stack waits for and on which host: an approval with approve-export, approve-import or approve-removal. result is moved, stays, decide (an administrator has to look where the stack runs) or not-begun, with the reason. todo names what is left to do outside of qhost, such as DNS records.

Example:
  qhost control move show <id> --output json`,

	"control move continue": `continue goes on with a move until it is over or --wait is up. That is how a move of your own control station, which has no service, goes on; it can be stopped and repeated at any time, and no stack gets a second handover. The host service goes on by itself: there the command makes it look at once, and only --wait follows it. When the move is over and a stack did not move, the command fails.

Example:
  qhost control move continue <id> --wait 2h`,

	"control move cancel": `cancel begins no other stack and takes the current one back: the source starts it again when it ran before. A stack that the target imports already is led to its end instead. Stacks that moved stay on the target.

Example:
  qhost control move cancel <id>`,

	"control passphrase": `passphrase changes the passphrase of your own control station, the vault in ~/.qatlas/qhost/control. It asks at the terminal, without echo, for the current passphrase, or with --recovery-key for the recovery key, then twice for the new passphrase. The recovery key stays valid. Neither is an argument, an environment variable or standard input. It never touches the control station of a host service, and an agent cannot run it.

Example:
  qhost control passphrase --recovery-key`,
}
