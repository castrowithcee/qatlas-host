package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(23, helptopics.Topic{Name: "profiles", Short: "Host profiles: the file format with its version, the check, the template, and the one-time password", Text: profilesShort, Full: profilesTopic})
}

const profilesShort = `A profile is a YAML file that says what a host should look like. It starts with the version of its format, and older versions stay readable.

- qhost profile template prints a commented template to fill in, in English or German (--language de).
- qhost profile check <file> says per entry whether it fits, differs from this host, does not fit the format or is valid but not supported yet. Only updates is compared with the host today. No network, no sudo, nothing changes.
- qhost profile assign <base|role|deviation> [file] and qhost profile unassign <layer> give a layer its profile or take it away, with sudo. qhost profile show prints the wanted state of the host per building block with the layer it comes from.
- qhost profile compare shows where the host differs from it, with the change that fixes each difference. sudo qhost profile apply runs those changes after --confirm.
- A plain password is allowed only in a one-time setup file (check --setup). It is never stored and never printed.

Examples:
- qhost profile template > host.yaml
- qhost profile check host.yaml
- sudo qhost profile assign role host.yaml
- qhost profile show
- qhost profile compare

The complete text is in the manual: man qhost.`

const profilesTopic = `A profile is a YAML file that says what a host should look like. It is built from fixed building blocks only, so it can never run anything. This version reads format version 1; the first line of every file is format: 1. A file with no version, an unknown one or a newer one is refused as a whole with a message, and a later version of qhost keeps reading every earlier version.

Building blocks of format 1 (each is an entry of the file):
- admin: the user (user), the public SSH keys (keys, at least one) and, only in a one-time setup file, the password (password). The password serves sudo only; the login uses the key.
- ssh: harden (key login only, no root login) and port, a number from 1 to 65535 or random for a random port from a sensible range.
- firewall: ports, each with port, proto (tcp or udp) and a reason that says why it is open.
- updates: automatic, whether security updates are installed automatically.
- recipes: a list of recipe names.
- areas: a list of purpose areas to show; deploy is the only one today.
qhost checks the format of all of them. A block is supported once qhost can read the actual state of the host and plan the change; today that is updates, whose change is updates.auto-setup: security updates only, no restart, at the place Updates of the host of the schedule. qhost has no action that turns automatic updates off, so automatic: false on a host that has them on is only shown. check shows every other valid entry as not-supported-yet.

Checking:
- qhost profile check [file] reads the file or standard input (up to 64 KiB) and prints entry, status and message. The status is fits, differs (valid, but the host is not as the entry wants, with what differs), not-read (the state of the host could not be read), does-not-fit or not-supported-yet. An unknown entry or field, a field given twice, anchors, and several YAML documents do not fit. Exit code 1 if an entry does not fit, 0 when the host only differs.
- The check reads the text and, for updates, the state of the host from the package manager and systemd. It uses no network, needs no sudo and changes nothing. A message names the field, never a value from the file.
- --setup reads the file as a one-time setup file, the only kind that may hold the password of the admin in plain text. The password is checked for its form only, never stored and never printed. Without --setup a password does not fit. Do not keep or share a file with a password.

Layers:
- A profile is a flat set of building blocks and knows no layer. A layer exists by assigning a profile to it: base is what every host needs (such as the admin, SSH hardening, the firewall and automatic updates), role is the purpose of the host (such as a web host with Docker and a reverse proxy), and deviation is what only this host has differently or additionally. Each layer has at most one profile.
- sudo qhost profile assign <layer> [file] checks the file (or standard input) as a stored profile, so a password does not fit, and writes it as the profile of the layer in /etc/qhost/profile, replacing the one the layer has. A file that does not fit is refused and nothing is written. sudo qhost profile unassign <layer> removes it. Both show the sentence and the commands first and change nothing without --confirm (exit code 2), run as the host change profile.assign and profile.unassign (qhost help host-admin) with journal and undo, and the Profiles page of Platform in the interface does the same. An agent may propose unassign but never assign.
- The files are base.yaml, role.yaml and deviation.yaml in /etc/qhost/profile, owned like the other configuration of the host service and readable by the administrators in the group qhost. A host without an assigned profile has no wanted state, and nothing changes for it.
- Merging works per building block: a higher layer (deviation above role above base) that holds a block replaces it as a whole, nothing of the lower block stays, not even a list entry. So every block comes from exactly one layer. qhost profile show and the Profiles page list each block with its layer and wanted value; --output json gives value as the structure itself.
- How a list reads, for the comparison with the host: the ports of the firewall mean exactly these ports, everything else is closed. A list of recipes means at least these recipes, and qhost never removes a recipe because a profile does not name it.
- An assigned profile changes nothing on the host by itself. qhost compares it with the host and changes something only after a confirmation.

Comparing and applying:
- qhost profile compare reads the host and prints per building block of the wanted state its layer, a status, what differs and the steps that fix it. The statuses are fits, differs, needs-root (only root can read it; run the command with sudo), not-read (reading failed) and not-supported-yet. Each step is an action of the host changes with its arguments. It changes nothing.
- The host service makes the same comparison without root every 15 minutes and after each change of the host. While something differs, the Overview names it, and the Profiles page of Platform compares anew when it opens. Without an assigned profile the host is not read and nothing is shown.
- A difference without a step is only shown: qhost has no action for it, or someone else leads that setup, such as the firewall of a control panel. qhost then leaves it alone.
- sudo qhost profile apply [block] runs the steps, all or those of one building block. It shows every sentence and command first and changes nothing without --confirm (exit code 2). Each step is its own change with journal and undo (qhost help host-admin); the first that does not stand ends the run. On the Profiles page, e asks for the next difference and runs it the same way.
- An agent may compare and propose a step: the steps in the JSON output name the action and its arguments (qhost help proposals). A person decides about it like about every proposal.

Template:
- qhost profile template prints the commented template, in English or with --language de in German. It holds placeholders only; fill them in, delete what you do not want, and check the file.
`
