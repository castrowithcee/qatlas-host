package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(94, helptopics.Topic{Name: "stack-move", Short: "Moving a stack to another host: export, import, check, and removing it from the old host", Text: stackMoveShort, Full: stackMoveTopic})
}

const stackMoveShort = `A stack moves as a whole through one encrypted file: export it on the old host, bring the file to the new one yourself, import it there, check it, and only then remove it from the old host.

- Old host: qhost stack move-check shop shows what blocks the move. sudo qhost stack export shop /root/shop.tar.age --confirm stops the stack, writes the file and shows its passphrase once.
- New host: sudo qhost stack import /root/shop.tar.age --confirm asks for the passphrase, shows a preview, makes /srv/shop as a source of its own and starts the stack. If it fails, it takes everything back.
- With --into <id|folder> the stack joins a source that exists on the new host instead, in one commit that is pushed when the source has a remote.
- Read the preview: an archive can come from anyone, and its stack runs with the rights its files ask for.
- The import also adds the routes of the stack and opens its ports, as the preview lists them. The certificate of a domain needs its DNS record to point to the new host; qhost sets no DNS records.
- Set up by hand on the new host: webhooks, grants, registry logins, external networks and volumes.
- When the stack works on the new host, sudo qhost stack remove shop deletes it on the old one.
- Both hosts need qhost and Docker. A stack of the system engine goes into the system engine, one of a rootless engine into a rootless engine. Agents cannot export or import.
- A control station of the role propose can lead the move instead: no file and no passphrase to carry, but a person approves the export, the import and the removal on each host with sudo qhost proposal approve. On the control station qhost control handover start, continue, show and cancel lead it; qhost stack handover list shows it on each host.

Example:
- sudo qhost stack import /root/shop.tar.age --plan

The complete text is in the manual: man qhost.`

const stackMoveTopic = `A stack moves from one host to another as a whole, through one encrypted file that you carry yourself. No host talks to the other. The old host keeps the stack until you remove it, so a failed move loses nothing.

1. Check on the old host:
- qhost stack move-check <stack> lists what blocks the move and what stays behind, such as external networks, webhooks, grants and registry logins. Clear the blocks first. A system path of the host (the Docker socket, /etc/localtime, /etc/timezone, /proc, /sys, /dev) only warns, and the import blocks when the new host lacks it; any other folder outside the stack folder blocks.

2. Export on the old host:
- sudo qhost stack export <stack> <file.tar.age> --confirm stops the stack, dumps its databases, writes the file and shows the passphrase once. Save it apart from the file. The stack stays stopped, so that the new host gets the last state.
- Bring the file to the new host, for example with scp. It holds every secret of the stack; delete the copies when the move is done.

3. Look at the preview on the new host:
- sudo qhost stack import <file.tar.age> --plan asks for the passphrase and shows what the import would do. Nothing is changed and no data is written to disk.
- Anyone can make such a file, and the stack gets the rights its compose files ask for. The preview names privileged services, the socket of the container engine, every folder of the host that a container mounts, also through a link of the archive, devices, capabilities and the commands of the settings, and what could not be checked.
- Blocks stop the import: a stack, Compose project, volume or folder that is there already, an overlap with a source, an image that does not exist for the architecture of the host, a port the stack publishes that is taken, a stack qhost cannot read, too little space. The data may take half of the free space, because it is unpacked first and then copied.
- For each route and port of the old host the preview says whether it is set up, there already, a conflict or not possible, with the reason and the command to do it by hand. A domain is a conflict when it has another route in qhost route list or when the labels of another stack or container name it. Routes need the reverse proxy of a recipe: sudo qhost software install traefik or caddy, best before the import. Ports need a firewall that qhost leads.
- For a certificate of Let's Encrypt the preview says where the DNS record of the domain points. Change it to the new host yourself when the stack is ready there; the proxy gets the certificate only then.

4. Import on the new host:
- sudo qhost stack import <file.tar.age> --confirm does it. The folder is /srv/<stack>, or the one of --folder, and must not exist. It becomes a local source without a remote with the stack at its root; qhost source remote gives it a remote later.
- On a host without a deploy service add --enable-deploy: that sets the service up and turns the area deploy on first. Both stay when the import is taken back. Docker must be there: sudo qhost software install docker.
- The files keep their owners as numbers and their modes without setuid and setgid. ACLs and other extended attributes do not move. The folder itself and secrets.env belong to root. A rootless engine differs, see below.
- Databases get their dump back; the output of a backup command is not loaded and stays in the archive.
- The import waits for the first run of the stack. A run whose HTTP check does not answer yet counts as imported, because its address may need a route.
- A service that gets a route joins the network with the proxy before that run, so no second rollout follows. If it cannot join, the route is added all the same and the import names qhost stack deploy <stack> as the step that is left.
- Then it adds the routes and opens the ports, each as a change of its own in qhost host journal. It opens only tcp ports that the firewall of the old host had open and that the compose files publish, with the reason of the old host. It looks for conflicts once more right before. What fails is taken back alone and named with the command; the stack runs on.

Into a source that exists:
- sudo qhost stack import <file.tar.age> --into <id|folder> --confirm puts the stack into that source, as a new folder with the name of the stack. qhost source list shows the sources. --folder and --enable-deploy do not go with it.
- The folder and the settings file .qatlas/qhost/<stack>.yaml get one commit, named after the person behind sudo. When the source has a remote, the commit is pushed, and the preview says where to. Data and secrets.env are never in it: qhost adds what it leaves out to the .gitignore of the folder.
- The blocks of qhost source move apply: the source is one root stack or cannot be read, the folder exists in it or overlaps another source, the settings file is there already, the name is taken or the Compose project would get another one, .env holds secret-like keys with a value and the source has a remote (without a remote this is only a note), a bind mount names the old folder with an absolute path.
- A stack that was the whole folder of its source on the old host cannot join a source; qhost stack move-check names it. Import it as a source of its own.
- The import stops before it makes anything when the remote cannot be fetched, when a merge or another Git operation is open in the source, or when the .gitignore of the source leaves the stack out.
- The other stacks of the source keep running. The stack stays stopped from its commit until its data is there.

5. Finish on the new host:
- Set up what the import names as not set up, and webhooks, grants, registry logins. External networks and volumes must exist before the import.
- Check that the stack works with its data.

6. Remove it from the old host:
- sudo qhost stack remove <stack> deletes the stack there with its data; only its history stays. See qhost help stack-removal. To go back instead, remove it on the new host, which also removes its routes there and asks for each of its ports, and start it on the old one with sudo qhost stack start <stack>.

A stack of a rootless engine:
- The new host needs rootless Docker for a user and its deploy service: sudo qhost deploy-service setup --rootless <user>. The user may have another name and another range of IDs than on the old host.
- The import takes the only rootless engine with a deploy service and shows it in the preview; with several, name it with --engine rootless:<user>. With --into it takes the engine that has the source. --enable-deploy sets up nothing for a rootless engine.
- The files of such a stack belong to numbers of the range of its user in /etc/subuid and /etc/subgid. The archive names the old range, and each owner, also in ACLs, gets the number it has in the new one. A number outside the old range, or one the new range has no place for, is a block with an example, and nothing is made. A range as large as the old one always fits.
- On the old host every file of the stack must belong to the range. A folder that was taken over may still hold files of root: the export names one and stops before it changes anything. Give them to the user of the engine with sudo chown -h <user>: <file>.
- The folder belongs to the user of the engine. /srv/<stack> fits; a --folder in the home directory of the user fits as well.
- Its ports are opened as for the system engine. The preview names a port below 1024 when the host does not let users listen on it (net.ipv4.ip_unprivileged_port_start); qhost does not change that. The reverse proxy reaches such a stack only through a port of the host: a route to a port the stack publishes is in the archive, and the preview names the command that adds it.
- qhost stack remove does not take stacks of a rootless engine. On the old host run docker compose down -v in the folder as the user of the engine, then sudo qhost source remove <folder>, and delete the folder.

If the import fails:
- A step that fails, or Ctrl-C, before the stack runs makes the import take back everything it made: the run, the source, the folder, the volumes, the dumps, the access of the deploy service and the images it pulled. It then says that nothing is left, or names exactly what is and how to remove it. The archive stays as it is.
- With --into the source stays with its other stacks and the commits of others. A commit of the import that is on the branch is reverted by another one, pushed when the source has a remote, and the error names both. When the remote refuses the commit there is none to revert. When the remote stops answering during the push, nobody can tell whether it has the commit: if it does not answer again, the stack stays in the source, stopped, and the error says how to remove it.
- After a kill -9 or a power cut half of an import can be left. Remove it with sudo qhost stack remove <stack>, then sudo qhost source remove <folder>, then delete the folder, and the volumes that are left with sudo docker volume rm <volume>. After --into only the first and the last command apply, and the hidden folder .qhost-import in the source goes as well if it is there. The private folder /var/lib/qhost-host/import is emptied by the next import; delete it by hand if there is none, since it can hold data and secrets of the stack.

Led by a control station (handover):
- A control station of the role propose can lead the move. Nobody carries a file or a passphrase: the new host makes a key for this one move, the old host encrypts the archive for it, and the control station passes it on without being able to read it. Each step is a proposal that a person approves with sudo qhost proposal approve <id>; see also qhost help proposals.
- Control station: qhost control handover preview <stack>... --from <old host> --to <new host> first tells, for several stacks, what blocks each and whether the new host has room for them together and no stack of the same name; it changes nothing. qhost control handover start <stack> --from <old host> --to <new host> proposes the export and shows the id. After each approval qhost control handover continue --id <id> --from <old host> --to <new host> does the next step: the transfer, the proposal of the import, the proposal of the removal. --wait 2h goes on by itself until an approval is missing. show tells how it stands, cancel ends it. Both hosts are coupled with the role propose (sudo qhost control invite --role propose).
- Several stacks: qhost control move start <stack>... --from <old host> --to <new host> leads them one after the other, each with a handover of its own, and goes on by itself after each approval. qhost control move show <id> names the step of each stack, the approval that is missing on which host, and what is left to do outside of qhost, such as DNS records. A stack that fails, is rejected or is blocked by the move check stays on the old host, and the next one begins. A host that does not answer is waited for. When nobody can know where a stack runs, its result is decide: look at both hosts before you start it anywhere. cancel takes the current stack back and begins no other. The host service goes on in the background, also after a restart; a person's own control station goes on only while qhost control move start or continue runs.
- Of a single handover the control station keeps nothing and can go on at any time, also after a restart: the transfer goes on where it stopped. Its host service transfers in the background; a person's own control station, as on a PC or a Mac, transfers as long as the command runs.
- Old host, stack-handover-export: the approval shows the move check, the name of the other host and the fingerprint of its key. Compare it with qhost stack handover list on the new host. The stack stops and stays stopped until the handover ends.
- New host, stack-handover-import: the approval shows the preview of qhost stack import and takes --folder or --into. Compare the checksum of the archive with qhost stack handover list on the old host. The checks, the steps and the way back are those of the import by hand.
- Old host, stack-handover-remove, once the new host proved the first run: the approval shows the plan of qhost stack remove and asks for the name of the stack. Without it the stack stays there, stopped. A stack of a rootless engine is not removed this way.
- When the export, the transfer or the import fails, is rejected or interrupted, or the handover is ended, the old host starts the stack again if it ran before. It does not when it cannot know whether the stack runs on the new host: then the handover has the state needs-admin. Start the stack on the old host with sudo qhost stack start <stack> only when it does not run on the new one.
- qhost control handover continue and cancel end a failed handover on the new host first, which makes an import impossible, and only then on the old one. When the new host does not answer and may have the whole archive, the old one is left as it is until it answers.
- An import that broke off half way, for example by a power cut, is needs-admin on the new host. Look at the stack there. If it runs rightly, run sudo qhost stack handover resolve <id> --outcome imported --confirm. Else remove what is left as described above, then run it with --outcome failed, and the old host can start the stack again.

Limits:
- A stack never changes the kind of its engine: from the system engine it goes only into a system engine, from a rootless engine only into a rootless engine.
- An archive of a rootless engine needs a qhost on the new host that knows it; an older one refuses it and says that only stacks of the system engine are imported.
- Export and import are for a person: no grant covers them, and the only proposals for them are those of a handover, which a person approves one by one.`
