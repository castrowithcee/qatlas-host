package cli

// vaultShortHelp is the short form of the commands about the vault of the host service.
var vaultShortHelp = map[string]string{
	"vault": `The vault encrypts the credentials of the host service, such as the secret parts of the channels of the host.

- status shows whether it is set up, open or locked; setup creates it, unlock opens a locked one, strict chooses how it opens after a restart, passphrase, recovery and renew-keys change the keys.
- The passphrase and the recovery key are asked for at the terminal, never as an argument; without a terminal the commands refuse.
- status needs no sudo for an administrator in the group qhost; the rest needs sudo. See 'qhost help host-vault'.

Example:
  qhost vault status`,

	"vault status": `status shows the state of the vault: none, locked or open, and why it is locked.

- It needs no sudo for an administrator in the group qhost.
- plain counts the credentials that lie unencrypted; notice names them when there is no vault.

Example:
  qhost vault status`,

	"vault setup": `setup creates the vault, takes the credentials of the host service into it and shows the recovery key once.

- It asks for the passphrase twice at the terminal. Keep the recovery key where the server does not hold it.
- Without --strict the host service opens the vault itself after a restart with a machine key that only root reads; with --strict only a person does.

Example:
  sudo qhost vault setup`,

	"vault unlock": `unlock opens a locked vault of the running host service.

- It asks at the terminal for the passphrase, or with --recovery-key for the recovery key.
- Nothing is written to the server.

Example:
  sudo qhost vault unlock`,

	"vault strict": `strict on lets only a person open the vault after a restart; strict off lets the machine key do it.

- It asks for the passphrase at the terminal.
- on deletes the stored machine key; off makes and stores a new one.

Example:
  sudo qhost vault strict on`,

	"vault passphrase": `passphrase changes the passphrase of the vault.

- It asks for the current passphrase, or with --recovery-key for the recovery key, then twice for the new one.
- The recovery key and the machine key stay valid.

Example:
  sudo qhost vault passphrase`,

	"vault recovery": `recovery replaces the recovery key and shows the new one once.

- It asks for the passphrase at the terminal. The old recovery key stops working at once.

Example:
  sudo qhost vault recovery`,

	"vault renew-keys": `renew-keys replaces the recovery key and the machine key of a vault that still holds an X25519 key.

- It asks for the passphrase at the terminal and shows the new recovery key once; keep it where the server does not hold it.
- Unless the vault is strict, it also stores a new machine key. The old keys stop working at once.
- status shows renew_keys while it is due.

Example:
  sudo qhost vault renew-keys`,
}
