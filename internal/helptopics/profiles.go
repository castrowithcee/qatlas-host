package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(23, helptopics.Topic{Name: "profiles", Short: "Host profiles: the file format with its version, the check, the template, and the one-time password", Text: profilesShort, Full: profilesTopic})
}

const profilesShort = `A profile is a YAML file that says what a host should look like. It starts with the version of its format, and older versions stay readable.

- qhost profile template prints a commented template to fill in, in English or German (--language de).
- qhost profile check <file> says per entry whether it fits, does not fit or is valid but not supported on this host yet. It only reads text: nothing runs, no network, no sudo, nothing changes.
- A plain password is allowed only in a one-time setup file (check --setup). It is never stored and never printed.
- sudo qhost setup --file <file> applies a setup file in the first setup after one confirmation and lists what stays open.

Examples:
- qhost profile template > host.yaml
- qhost profile check host.yaml
- sudo qhost setup --file setup.yaml

The complete text is in the manual: man qhost.`

const profilesTopic = `A profile is a YAML file that says what a host should look like. It is built from fixed building blocks only, so it can never run anything. This version reads format version 1; the first line of every file is format: 1. A file with no version, an unknown one or a newer one is refused as a whole with a message, and a later version of qhost keeps reading every earlier version.

Building blocks of format 1 (each is an entry of the file):
- admin: the user (user), the public SSH keys (keys, at least one) and, only in a one-time setup file, the password (password). The password serves sudo only; the login uses the key.
- ssh: harden (key login only, no root login) and port, a number from 1 to 65535 or random for a random port from a sensible range.
- firewall: ports, each with port, proto (tcp or udp) and a reason that says why it is open.
- updates: automatic, whether security updates are installed automatically.
- recipes: a list of recipe names.
- areas: a list of purpose areas to show; deploy is the only one today.
qhost profile check only checks: it shows a valid entry as not-supported-yet, because applying a profile to a host that runs already is a later step. A one-time setup file is applied by the first setup: sudo qhost setup --file <file>, or p on its page with the text pasted, checks the file against the host, shows per entry what fits and every change with its commands, runs what fits after one confirmation and lists the rest with where to do it in qhost (see qhost setup --help).

Checking:
- qhost profile check [file] reads the file or standard input (up to 64 KiB) and prints entry, status and message. The status is fits, does-not-fit or not-supported-yet. An unknown entry or field, a field given twice, anchors, and several YAML documents do not fit. Exit code 1 if an entry does not fit.
- The check only reads text. It runs nothing, uses no network, needs no sudo and changes nothing. A message names the field, never a value from the file.
- --setup reads the file as a one-time setup file, the only kind that may hold the password of the admin in plain text. The password is checked for its form only, never stored and never printed. Without --setup a password does not fit. Do not keep or share a file with a password.

Template:
- qhost profile template prints the commented template, in English or with --language de in German. It holds placeholders only; fill them in, delete what you do not want, and check the file.
`
