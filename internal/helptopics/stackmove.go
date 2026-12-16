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
- Set up by hand on the new host: routes, ports, webhooks, grants, registry logins, external networks and volumes.
- When the stack works on the new host, sudo qhost stack remove shop deletes it on the old one.
- Both hosts need qhost and Docker; only stacks of the system engine move. Agents cannot export or import.

Example:
- sudo qhost stack import /root/shop.tar.age --plan

The complete text is in the manual: man qhost.`

const stackMoveTopic = `A stack moves from one host to another as a whole, through one encrypted file that you carry yourself. No host talks to the other. The old host keeps the stack until you remove it, so a failed move loses nothing.

1. Check on the old host:
- qhost stack move-check <stack> lists what blocks the move and what stays behind, such as external networks, webhooks, grants and registry logins. Clear the blocks first.

2. Export on the old host:
- sudo qhost stack export <stack> <file.tar.age> --confirm stops the stack, dumps its databases, writes the file and shows the passphrase once. Save it apart from the file. The stack stays stopped, so that the new host gets the last state.
- Bring the file to the new host, for example with scp. It holds every secret of the stack; delete the copies when the move is done.

3. Look at the preview on the new host:
- sudo qhost stack import <file.tar.age> --plan asks for the passphrase and shows what the import would do. Nothing is changed and no data is written to disk.
- Anyone can make such a file, and the stack gets the rights its compose files ask for. The preview names privileged services, the socket of the container engine, every folder of the host that a container mounts, also through a link of the archive, devices, capabilities and the commands of the settings, and what could not be checked.
- Blocks stop the import: a stack, Compose project, volume or folder that is there already, an overlap with a source, an image that does not exist for the architecture of the host, a stack qhost cannot read, too little space. The data may take half of the free space, because it is unpacked first and then copied.

4. Import on the new host:
- sudo qhost stack import <file.tar.age> --confirm does it. The folder is /srv/<stack>, or the one of --folder, and must not exist. It becomes a local source without a remote with the stack at its root; qhost source remote gives it a remote later.
- On a host without a deploy service add --enable-deploy: that sets the service up and turns the area deploy on first. Both stay when the import is taken back. Docker must be there: sudo qhost software install docker.
- The files keep their owners as numbers and their modes without setuid and setgid. ACLs and other extended attributes do not move. The folder itself and secrets.env belong to root.
- Databases get their dump back; the output of a backup command is not loaded and stays in the archive.
- The import waits for the first run of the stack. A run whose HTTP check does not answer yet counts as imported, because its address may need a route.

Into a source that exists:
- sudo qhost stack import <file.tar.age> --into <id|folder> --confirm puts the stack into a source of the system engine, as a new folder with the name of the stack. qhost source list shows the sources. --folder and --enable-deploy do not go with it.
- The folder and the settings file .qatlas/qhost/<stack>.yaml get one commit, named after the person behind sudo. When the source has a remote, the commit is pushed, and the preview says where to. Data and secrets.env are never in it: qhost adds what it leaves out to the .gitignore of the folder.
- The blocks of qhost source move apply: the source is one root stack or cannot be read, the folder exists in it or overlaps another source, the settings file is there already, the name is taken or the Compose project would get another one, .env holds secret-like keys with a value and the source has a remote (without a remote this is only a note), a bind mount names the old folder with an absolute path.
- A stack that was the whole folder of its source on the old host cannot join a source; qhost stack move-check names it. Import it as a source of its own.
- The import stops before it makes anything when the remote cannot be fetched, when a merge or another Git operation is open in the source, or when the .gitignore of the source leaves the stack out.
- The other stacks of the source keep running. The stack stays stopped from its commit until its data is there.

5. Finish on the new host:
- Set up what the preview lists as not set up: the routes with qhost route add, the ports of the firewall, webhooks, grants, registry logins. External networks and volumes must exist before the import.
- Check that the stack works with its data.

6. Remove it from the old host:
- sudo qhost stack remove <stack> deletes the stack there with its data; only its history stays. See qhost help stack-removal. To go back instead, remove it on the new host and start it on the old one with sudo qhost stack start <stack>.

If the import fails:
- A step that fails, or Ctrl-C, makes the import take back everything it made: the run, the source, the folder, the volumes, the dumps, the access of the deploy service and the images it pulled. It then says that nothing is left, or names exactly what is and how to remove it. The archive stays as it is.
- With --into the source stays with its other stacks and the commits of others. A commit of the import that is on the branch is reverted by another one, pushed when the source has a remote, and the error names both. When the remote refuses the commit there is none to revert. When the remote stops answering during the push, nobody can tell whether it has the commit: if it does not answer again, the stack stays in the source, stopped, and the error says how to remove it.
- After a kill -9 or a power cut half of an import can be left. Remove it with sudo qhost stack remove <stack>, then sudo qhost source remove <folder>, then delete the folder, and the volumes that are left with sudo docker volume rm <volume>. After --into only the first and the last command apply, and the hidden folder .qhost-import in the source goes as well if it is there. The private folder /var/lib/qhost-host/import is emptied by the next import; delete it by hand if there is none, since it can hold data and secrets of the stack.

Limits:
- Only stacks of the system engine move, and only into a source of the system engine or one of their own.
- Export and import are for a person: no grant covers them and no proposal carries them.`
