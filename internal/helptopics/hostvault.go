package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(135, helptopics.Topic{Name: "host-vault", Short: "The vault that encrypts the credentials of the host service: set up, open, strict way, keys", Text: vaultShort, Full: vaultTopic})
}

const vaultShort = `The vault encrypts the credentials of the host service, such as the secret parts of the notification channels of the host. Without a vault they lie unencrypted, readable by the host service only, and a doctor info and the terminal interface say so. An administrator sets the vault up; an update never does.

- qhost vault status needs no sudo for an administrator in the group qhost; every other command needs sudo.
- Passphrase and recovery key are asked for at the terminal without echo, never as an argument or an environment variable; without a terminal the commands refuse.
- By default the host service opens the vault after a restart with a machine key that only root reads. With --strict only a person opens it: qhost vault unlock, or the terminal interface.
- A locked vault shows in qhost doctor and in the terminal interface; the functions that need credentials, such as notify add and notify test, answer vault-locked.

Examples:
- sudo qhost vault setup
- qhost vault status
- sudo qhost vault unlock

The complete text is in the manual: man qhost.`

const vaultTopic = `The vault encrypts the credentials of the host service: the secret parts of the notification channels of the host, and later others. The credentials of a deploy service stay with it and are not in this vault. Without a vault the credentials of the host service lie in files only the host service can read. Setting a vault up is the choice of an administrator, never of an update: a host that had credentials before the vault keeps them unencrypted until then, and qhost doctor (an info finding) and the terminal interface (Platform > Host channels) say so. Commands (status runs without sudo for an administrator in the group qhost, the rest needs sudo; the host service must run):
- qhost vault status: the state (none, locked or open), strict, why a vault is locked (strict, no-machine-key, wrong-machine-key or failed) and the number of credentials that lie unencrypted, and renew_keys, which is true while a key of the vault still is an X25519 key
- sudo qhost vault setup [--strict]: asks for the passphrase twice at the terminal, creates the vault, takes the credentials of the host service into it, removes them unencrypted and shows the recovery key exactly once. Keep that key where the server does not hold it: it opens the vault if the passphrase is lost. Without --strict it also stores the machine key
- sudo qhost vault unlock [--recovery-key]: opens a locked vault of the running service with the passphrase or the recovery key
- sudo qhost vault strict on|off: on removes the machine key from the vault and deletes the stored one, so after a restart only a person opens it; off makes a new machine key and stores it
- sudo qhost vault passphrase [--recovery-key]: changes the passphrase; the recovery key and the machine key stay valid
- sudo qhost vault recovery: replaces the recovery key and shows the new one exactly once; the old one stops working
- sudo qhost vault renew-keys: asks for the passphrase, replaces the recovery key (shown exactly once) and, unless the vault is strict, makes and stores a new machine key; the old keys stop working

Hybrid key: a vault with an X25519 key moves to a hybrid key, which also resists future quantum computers, when it is unlocked with the passphrase. The recovery key and the machine key keep opening it until they are renewed. While one of them still is an X25519 key, status shows renew_keys, the terminal interface shows a note and qhost doctor an info finding; sudo qhost vault renew-keys (in the terminal interface: Renew keys) ends that. Until then the hybrid key is only as safe as the old one.

Input: a passphrase and a recovery key are read at the terminal without echo, through the controlling terminal even when standard input is a pipe. They are never an argument or an environment variable, and a process without a terminal, such as an agent or a script, is refused. --stdin makes a command read them as lines on standard input instead: the terminal interface uses it to hand over what a person pasted into a hidden field, and it is refused when standard input is a terminal. Nothing of a passphrase or a key appears in an output, a log, an error or the process list, except the recovery key that setup, recovery and renew-keys show once.

Opening: after a restart the host service opens the vault itself with the machine key, which only root reads, which no backup takes along and which systemd hands to the service at its start (credential vault-machine-key, named by the drop-in below, which exists only while the key does); the service never reads it from a file it can read itself. With the strict way, chosen at setup or with strict on, the vault stays locked until a person opens it with the passphrase or the recovery key at a terminal (also over SSH) or in the terminal interface; never through a file on the server. Until then the functions that need credentials, such as notify add and notify test, answer vault-locked, and qhost doctor reports the locked vault with the way to open it.

Setting up with the first credentials: sudo qhost notify add without --engine at a terminal, as root and without a vault, first offers to set one up (default no; declining stores the credentials unencrypted as before). Without a terminal there is no offer, only a note after the channel is stored.

Machine key: root writes it to /var/lib/qhost-host/vault/machine-key (folder 0700, file 0600), without following a link and atomically, and adds the drop-in /etc/systemd/system/qhost.service.d/20-vault-machine-key.conf (0644, LoadCredential=) with systemctl daemon-reload; strict on removes both. A unit that names a missing key does not start, so the drop-in is never part of the unit itself. qhost doctor checks owner and mode of the key and that the drop-in exists exactly while the key does. It protects copies of the configuration and backups that leave the host. It does not protect against root on the running host or a snapshot of the whole disk.

Uninstall: the drop-in is deleted; /var/lib/qhost-host, with the machine key, and /var/lib/qhost, with the vault, stay when qhost uninstall runs and are deleted by --purge (see qhost help deploy-setup).`
