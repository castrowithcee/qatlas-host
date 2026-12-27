package cli

// profileShortHelp is the short form of the commands about host profiles.
var profileShortHelp = map[string]string{
	"profile": `A profile is a YAML file that says what a host should look like. Every file starts with the version of its format.

- check reads a file or pasted text and says per entry whether it fits, differs from this host or does not fit the format. Updates, recipes and purpose areas are compared with the host, with sudo also the administrator, SSH and the firewall.
- template prints a commented template to fill in, in English or German.
- check and template use no network and no sudo, and nothing changes on the host.
- assign and unassign give a layer (base, role or deviation) its one profile or take it away, with sudo. show merges the layers per building block and names the layer of each.
- compare shows where the host differs from its assigned profiles, and apply brings it there after --confirm, with sudo.
- source takes profiles from a Git repository, with or without a remote, and export prints this host as a profile, with sudo.
- A plain password is allowed only in a one-time setup file and is never stored or printed. See 'qhost help profiles'.

Example:
  qhost profile template > host.yaml`,

	"profile check": `check reads a file, or standard input, and prints one line per entry.

- fits: the entry is valid and, for updates, recipes and areas, with sudo also admin, ssh and firewall, this host is as it wants. differs: valid, but this host is not as it wants; the message says what differs. not-read: the state of the host could not be read. needs-root: run the check with sudo. does-not-fit: the reason follows, without any value from the file.
- A missing, unknown or newer format version refuses the whole file. Exit code 1 if an entry does not fit, 0 when the host only differs.
- --setup reads the file as a one-time setup file that may hold the admin password in plain text. It is checked for its form only and never stored or printed.

Examples:
  qhost profile check host.yaml
  qhost profile check --setup setup.yaml
  cat host.yaml | qhost profile check`,

	"profile template": `template prints the commented template of the current format version.

- English by default, German with --language de.
- It holds placeholders only, and the password line is commented out.
- Fill it in, then check it with qhost profile check.

Example:
  qhost profile template --language de > host.yaml`,

	"profile assign": `assign gives a layer its profile, from a file or standard input, and replaces the one it had.

- The layers are base (what every host needs), role (the purpose of the host) and deviation (what only this host has differently).
- The file is checked first, and a profile with a password or an entry that does not fit is refused. It is written to /etc/qhost/profile/<layer>.yaml.
- It needs sudo and shows the commands first; without --confirm it changes nothing (exit code 2). An assigned profile changes nothing on the host by itself.

Example:
  sudo qhost profile assign role web.yaml --confirm`,

	"profile unassign": `unassign takes the profile away from a layer.

- It needs sudo and shows the commands first; without --confirm it changes nothing (exit code 2).
- The journal keeps the file, so that sudo qhost host undo puts it back.

Example:
  sudo qhost profile unassign deviation --confirm`,

	"profile show": `show merges the assigned profiles and prints each building block with the layer it comes from. With the name of a shipped profile it prints that profile as a file.

- A higher layer that holds a building block replaces it as a whole, so each block has exactly one layer.
- A profile taken from the profile source also shows its file and commit, one that a control station proposed the station.
- A host without an assigned profile prints nothing. It runs without sudo for an administrator in the group qhost.
- A shipped profile (see profile list) comes out as a commented file in English, or in German with --language de. Save it, change it and assign it.

Examples:
  qhost profile show --output json
  qhost profile show secure-base > base.yaml`,

	"profile list": `list prints the profiles that come with qhost: name, layer and a short description.

- The layer says where it fits: base (what every host needs) or role (the purpose of the host).
- The description is English, or German with --language de.
- The first setup offers the same profiles; qhost profile show <name> prints one as a file.

Example:
  qhost profile list`,

	"profile compare": `compare shows where this host differs from its assigned profiles.

- One row per building block: the layer, the status, what differs and the change that fixes it. Statuses: fits, differs, needs-root, not-read. A row that fits can name what else is worth knowing.
- A row that differs without a change is only shown: qhost has no action for it, or someone else leads that setup.
- It changes nothing. Without sudo it leaves out what only root can read (needs-root). A host without an assigned profile prints nothing.

Examples:
  qhost profile compare --output json
  sudo qhost profile compare`,

	"profile export": `export prints this host as a profile without secrets, or saves it with --out <file>.

- Comments at its top name what the profile does not carry or qhost could not read. Data and secrets are a matter of the backup.
- The administrator is you, else the only one; with several, --admin chooses.
- It needs sudo and changes nothing on the host. An existing file is replaced only after a question, without a terminal only with --overwrite.
- Keep the file in a Git repository of your own, commit it yourself and set that as the profile source.

Examples:
  sudo qhost profile export
  sudo qhost profile export --out host.yaml`,

	"profile apply": `apply brings this host to its assigned profiles.

- It runs the changes that compare shows, all or only those of one building block, each with its own journal entry and undo.
- It needs sudo and shows every sentence and command first; without --confirm it changes nothing (exit code 2).
- The first change that does not stand ends the run; the ones before it stay.
- Every port that the profile does not name is closed in a step of its own, shown with its reason and what listens on it. The ports of SSH and of the VPN of qhost are never closed.
- A new SSH port and a firewall that is turned on are taken back after 10 minutes (--revert-after sets another time) unless you confirm them from a new login, for the port on that port. The run ends there, and no other change of the profile runs until then.

Examples:
  sudo qhost profile apply
  sudo qhost profile apply updates --confirm`,
}
