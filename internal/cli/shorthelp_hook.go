package cli

// hookShortHelp is the short form of the commands about webhooks and the deploy keys.
var hookShortHelp = map[string]string{
	"hook": `A webhook is a secret address of the webhook receiver that lets a call make qhost check one stack at once and, in automatic mode, update it.

- add and remove need root; list needs no sudo for administrators.
- The receiver comes first: 'sudo qhost hook-service setup'.
- See 'qhost help hook-setup'.

Example:
  qhost hook list`,

	"hook add": `add creates a secret for the stack, stores only its hash and prints the path /hook/<secret> with the address the receiver listens on.

- The path is shown once and cannot be read again; replace a lost secret by adding another hook and removing the old one. A stack may have several hooks.
- A call of the path as POST without content makes qhost check the stack within seconds. The stack needs the update trigger webhook or interval; with window the hook is stored and add warns.
- It needs root and the receiver set up. A configuration that does not parse is never overwritten.

Example:
  sudo qhost hook add shop`,

	"hook list": `list shows each hook with its id, stack, instance (system or the user of a rootless engine) and created.

- created is the time the hook was added in UTC, a dash (empty in JSON) for a hook added before the time was kept.
- It never shows a hash or a secret.
- Root and the administrators of the group qhost may use it.

Example:
  qhost hook list`,

	"hook remove": `remove deletes the hook with the id from the configuration.

- Its secret then gets 404 at the receiver within ten seconds, and the secret address cannot be brought back.
- At a terminal it asks first (default no); without a terminal it refuses unless --yes is given, with --agent --yes is always needed.
- It needs root and the receiver set up. A configuration that does not parse is never overwritten.

Example:
  sudo qhost hook remove <id> --yes`,

	"hook-service": `The webhook receiver is its own service, set up on request, that turns a call of a secret address into an empty marker for a stack.

- See 'qhost help hook-setup'.

Example:
  sudo qhost hook-service setup`,

	"hook-service setup": `setup creates what the webhook receiver needs and starts it: the system user and group qhost-hook, its configuration, the marker folders and the unit qhost-hook.service, which it enables and starts.

- The user never joins the group docker or qhost. A running deploy service whose marker folder it creates is restarted with systemctl try-restart; a stopped one stays stopped.
- --listen <host:port> sets the address; the port must be above 1024. Without it the first setup listens only locally and a later setup keeps the stored address.
- The receiver speaks plain HTTP: for an address that is not local a reverse proxy should provide HTTPS.
- It needs root and first shows what it will do; without --confirm it stops there and changes nothing. A repeated setup changes nothing, a stopped one continues from its step.

Example:
  sudo qhost hook-service setup --listen 127.0.0.1:8099 --confirm`,

	"key": `The service keeps the deploy keys. It creates one itself (generate) or stores one you already have (set).

- The private key never leaves the service; the public key is entered in the git platform.
- A git platform accepts a deploy key in one repository only, so every stack folder has its own key: without --dir the commands manage the key of the folder bound first, with --dir the key of that folder, also before it is bound.
- show needs no sudo for an administrator in the group qhost; generate and set need sudo.

Example:
  qhost key show`,

	"key generate": `generate creates a new Ed25519 key in the service and prints its public part in authorized_keys format with the SHA256 fingerprint.

- An existing key is kept and the command refuses; --replace replaces it, and the old key stops working at once.
- It needs sudo.

Example:
  sudo qhost key generate`,

	"key set": `set stores a private key you already have as the deploy key and prints its public part with the SHA256 fingerprint.

- The key is read without echo at a terminal (it ends with the END line), otherwise from standard input; --file reads it from a file. It is never an argument.
- It must be an OpenSSH private key without passphrase, Ed25519 or RSA of at least 3072 bits, at most 16 KiB.
- An existing key is kept and the command refuses; --replace replaces it, and the old key stops working at once.

Example:
  sudo qhost key set --file <key-file>`,

	"key show": `show prints the public part of the deploy key in authorized_keys format with its SHA256 fingerprint, for entry in the git platform.

- It needs no sudo for an administrator in the group qhost.

Example:
  qhost key show`,
}
