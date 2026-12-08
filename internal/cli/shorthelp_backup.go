package cli

// backupShortHelp is the short form of the commands about the backups of the host.
var backupShortHelp = map[string]string{
	"backup": `The backups of the host go with restic to targets off the host: a folder or an extra disk, SFTP, S3 or a restic REST server.

- The list of the targets holds no secret: /etc/qhost/backup.json, readable by the group qhost.
- The key of the backups and the access are encrypted with systemd-creds below /etc/credstore.encrypted, never in plain text.
- Setting up a target shows its key once and sets up nothing until you confirm that you saved it.
- Backups of a stack before an update are 'qhost stack backup'.

Example:
  qhost backup target list`,

	"backup target": `list reads the targets without sudo for an administrator in the group qhost. add, check, show-key and remove run as root.

- Each change first shows the sentence and the exact commands and changes nothing without --confirm (exit code 2).
- Each run is a journal entry and reaches the action log, never with the key or the access.
- An agent cannot propose any of them. See 'qhost help host-admin'.

Example:
  sudo qhost backup target check offsite --confirm`,

	"backup target list": `list prints each target with its kind, the repository without credentials, how it logs in and the files of its encrypted key and access.

- A missing list means no target.

Example:
  qhost backup target list`,

	"backup target add": `add sets up a target: local path=, sftp host= user= auth=key|password path= [port=], s3 endpoint= bucket= [path=], rest url= [user=].

- A secret is never an argument: --ssh-key-file names the private key of sftp with auth=key, passwords and S3 keys are asked for at the terminal.
- It shows a new key once; type its last group to confirm that you saved it, or nothing is set up.
- It encrypts the key and the access, runs restic init and adds the target to the list.

Example:
  sudo qhost backup target add disk local path=/srv/backup --confirm`,

	"backup target check": `check shows the free space where the target has one (a folder, SFTP) and opens the repository with restic and the key.

- The output appears while it runs. It changes nothing.

Example:
  sudo qhost backup target check offsite --confirm`,

	"backup target show-key": `show-key decrypts the key of the backups of a target and shows it in the field key of the report.

- The journal and the action log record that it was shown, never the key. An agent cannot run it.

Example:
  sudo qhost backup target show-key offsite --confirm`,

	"backup target remove": `remove deletes the encrypted key and access of a target and takes it off the list.

- The repository at the target stays; only the key you saved opens it. It cannot be undone.

Example:
  sudo qhost backup target remove offsite --confirm`,
}
