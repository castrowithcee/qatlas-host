package cli

// profileShortHelp is the short form of the commands about host profiles.
var profileShortHelp = map[string]string{
	"profile": `A profile is a YAML file that says what a host should look like. Every file starts with the version of its format.

- check reads a file or pasted text and says per entry whether it fits, does not fit, or is valid but not supported on this host yet.
- template prints a commented template to fill in, in English or German.
- Both only read text: nothing runs, no network, no sudo, nothing changes on the host.
- A plain password is allowed only in a one-time setup file and is never stored or printed. See 'qhost help profiles'.

Example:
  qhost profile template > host.yaml`,

	"profile check": `check reads a file, or standard input, and prints one line per entry.

- fits: the entry is valid and this host supports it. does-not-fit: the reason follows, without any value from the file. not-supported-yet: valid, but this host cannot apply it yet.
- A missing, unknown or newer format version refuses the whole file. Exit code 1 if an entry does not fit.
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
}
