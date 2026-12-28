package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// notFunctions are the command lines that are no function of qhost for an agent to call, each with its reason.
var notFunctions = map[string]string{
	"tui":                        "opens the terminal interface, which calls the same functions itself",
	"setup":                      "a person secures a new host in the terminal interface; an agent never sets up who may log in",
	"mcp":                        "serves the functions as tools over standard input and output, so it is the way to them and no function itself",
	"mcp check":                  "tells a person, before they set up an agent, whether the access stands and what the account risks",
	"manpage":                    "writes the manual pages of the program",
	"logs":                       "reads the system log of the host with the rights of an admin; agents never read it through this command",
	"profile check":              "reads a profile file or text locally and answers from the text alone, no service is asked",
	"profile template":           "prints a text of the program that reads no service",
	"profile list":               "lists the profiles of the program, which read no service",
	"profile export":             "reads the whole host as root and may write a file; a person runs it with sudo, an agent gets no way to it",
	"profile assign":             "changes the host as root and takes the profile text from a file or standard input; an agent gets no access to files, and the action profile.assign is not proposable",
	"profile unassign":           "changes the host as root; an agent proposes the action profile.unassign, and an admin applies it with sudo",
	"profile source take":        "changes the host as root; which state of the profile source becomes the wanted state is decided by a person, the action profile.take is not proposable",
	"profile source probe":       "connects to a Git server as root to show its host key, which a person confirms; the interface of an agent does not reach other hosts",
	"version":                    "prints the version of the program",
	"agent-guide":                "prints or writes the guide for agents, a text of the program that reads no service",
	"run":                        "runs the host service process in the foreground",
	"deploy-service run":         "runs the deploy service process in the foreground",
	"hook-service run":           "runs the webhook receiver process in the foreground",
	"heavy hold":                 "holds a turn in the line of heavy tasks for a unit of the system until the unit ends",
	"deploy-service prepare":     "is the start step of the deploy service unit, which runs its transitions before it opens its channel",
	"update postinstall":         "is the step of the installer after it started the host service, which runs the transitions and restarts the service",
	"deploy-service started":     "is the step after the start of the deploy service unit, which removes the account of earlier releases",
	"control serve":              "is the forced command of the control station account, which answers its questions on standard input and output",
	"control invite":             "gives a person a token to couple a control station; an agent never gets access to who may reach the host",
	"control passphrase":         "a person changes the passphrase of the own control station at a terminal; an agent never opens it",
	"vault renew-keys":           "a person renews the recovery key and the machine key at a terminal and keeps the new recovery key; an agent has vault.recovery and vault.mode",
	"backup describe":            "is a step of the service of the regular backup, which writes the description of the host into the running backup",
	"software as-user":           "is a step of the install and the removal of a tool in the home of a user, which runs as that user",
	"backup in-engine":           "is a step of the restore of a stack, which runs in the user namespace of a rootless engine",
	"backup target add":          "a person sets up a backup target and confirms that the key shown once is saved; an agent never sees the key",
	"network domain add":         "changes the host as root; an agent proposes the action network.domain-add, and an admin applies it with sudo",
	"network domain remove":      "changes the host as root; an agent proposes the action network.domain-remove, and an admin applies it with sudo",
	"network public":             "turns on a request to an outside service as root; only an admin decides it, the action network.public is not proposable",
	"vpn hub setup":              "changes the host as root; an agent proposes the action vpn.hub-setup, and an admin applies it with sudo",
	"vpn hub export":             "the package holds the private key of the hub; a person makes it with a password of their own, and no tool makes, reads or imports it",
	"vpn hub import":             "the package holds the private key of the hub; a person imports it, the action vpn.hub-import is not proposable",
	"vpn hub dns":                "the check belongs to the move of the hub, which a person leads with export and import",
	"vpn hub remove":             "changes the host as root and cannot be undone; only an admin decides it, the action is not proposable",
	"vpn members invite":         "a person invites a host into the VPN and hands the invitation over; the action vpn.member-invite is not proposable",
	"vpn members accept":         "a person pastes the answer of a new host, which lets it into the VPN; the action vpn.member-add is not proposable",
	"vpn members remove":         "who may reach the hosts through the VPN is decided by a person; the action vpn.member-remove is not proposable",
	"vpn join":                   "a person pastes the invitation of the hub, and the host makes its private key; the action vpn.join is not proposable",
	"vpn devices add":            "a person adds a device and alone sees its private key once; the action vpn.device-add is not proposable",
	"vpn devices remove":         "who may reach the hosts through the VPN is decided by a person; the action vpn.member-remove is not proposable",
	"vpn ssh close":              "closing SSH to the outside can lock everyone out when the VPN fails; only an admin decides it, the action ssh.close-external is not proposable",
	"vpn ssh open":               "changes the host as root; an agent proposes the action ssh.open-external, and an admin applies it with sudo",
	"vpn take-over":              "a person takes over a WireGuard that is there and renames its interface; the action vpn.take-over is not proposable",
	"backup target snapshots":    "lists the snapshots with the key of the target, which only a person lets happen; the action backup.list-snapshots is not proposable",
	"backup target show-key":     "shows the key of the backups to a person; an agent never sees it",
	"backup target keep-keys":    "decrypts the keys of the backups to hand them to control stations, which only a person lets happen; the action backup.keep-keys is not proposable",
	"backup browse":              "lists a snapshot with the key of the target, which only a person lets happen",
	"backup restore":             "overwrites files with a snapshot as root; only a person decides it, the action backup.restore-files is not proposable",
	"backup export":              "writes every secret of the host into one archive file as root; only a person decides it, the action backup.export is not proposable",
	"backup import":              "overwrites files with the content of an archive file as root; only a person decides it, the action backup.import-files is not proposable",
	"backup import-stack":        "replaces the data of a stack with an archive file as root; only a person decides it, the action backup.import-stack is not proposable",
	"stack export":               "writes the secrets and the data of a stack into an archive as root and shows its passphrase; only a person decides it, the action stack.export is not proposable",
	"stack import":               "sets up a stack from an archive as root, with the rights its files ask for; only a person decides it, the action stack.import is not proposable",
	"stack handover resolve":     "says as root whether a stack that was handed over runs here, which decides whether it may start on the other host; only a person decides it",
	"backup archive":             "reads an archive file the person names; an agent has no access to files",
	"backup restore-packages":    "installs packages and their sources from a snapshot as root; only a person decides it, the action backup.restore-packages is not proposable",
	"backup restore-recipes":     "installs software and writes the settings of Docker from a snapshot as root; only a person decides it, the action backup.restore-recipes is not proposable",
	"backup restore-accounts":    "creates accounts, administrators included, from a snapshot as root; only a person decides it, the action backup.restore-accounts is not proposable",
	"backup restore-services":    "writes units, jobs and admin rules of a snapshot as root and starts them; only a person decides it, the action backup.restore-services is not proposable",
	"backup restore-data":        "writes the files of a snapshot into the folders of the host as root; only a person decides it, the action backup.restore-data is not proposable",
	"backup restore-qhost":       "replaces the channels, credentials and vault of qhost with a snapshot as root; only a person decides it, the action backup.restore-qhost is not proposable",
	"backup restore-deploy":      "sets up deploy services with the credentials and sources of a snapshot as root; only a person decides it, the action backup.restore-deploy is not proposable",
	"backup restore-stacks":      "replaces the data of stacks with a snapshot as root and starts them; only a person decides it, the action backup.restore-stacks is not proposable",
	"backup restore-firewall":    "opens ports of a snapshot to everyone as root. Only a person decides it and confirms it from a new login, the action backup.restore-firewall is not proposable",
	"backup restore-stations":    "lets the control stations of a snapshot into this server as root. Only a person decides it, the action backup.restore-stations is not proposable",
	"backup restore-ssh":         "replaces the SSH keys and changes SSH settings of this server from a snapshot as root. Only a person decides it and confirms it from a new login, the action backup.restore-ssh is not proposable",
	"backup restore-stack":       "replaces the data of a stack with a snapshot as root; only a person decides it, the action backup.restore-stack is not proposable",
	"backup adopt":               "a person takes over a backup by typing the key of its repository; an agent never sees the key",
	"control pair":               "is the forced command of an invitation, which registers the key of a control station read on standard input",
	"root-helper":                "runs one task of the root helper on the connection its socket unit hands over",
	"program-check":              "is what the unit of the daily comparison of the installed programs starts; a person starts the unit with host security check",
	"file-check":                 "is what the unit of the daily look for changed system files starts; a person starts the unit with host security check-files",
	"station-runner":             "runs an order a control station signed, on the connection its socket unit hands over",
	"break-in-reaction":          "answers one suspicion of a break-in on the connection its socket unit hands over",
	"host security reaction on":  "lets qhost end a login and block an address without asking; only a person decides that, the action security.reaction is not proposable",
	"host security reaction off": "takes a protection of the host away; only a person decides that, the action security.reaction is not proposable",
	"root-helper revert":         "is what the order of a change with a deadline starts when the deadline has passed",

	"backup restore-host":         "leads a person through the restore of the host as root; every step of it is decided by a person alone",
	"backup restore-host start":   "starts the guided restore, which only a person leads",
	"backup restore-host skip":    "leaves out a step of the guided restore, which only a person decides",
	"backup restore-host done":    "says that a person did a step of the guided restore",
	"backup restore-host discard": "forgets the progress of the guided restore, which only a person decides",
}

// actingGroups are the commands that have subcommands and act on their own as well.
var actingGroups = map[string]bool{"audit": true, "update": true, "mcp": true, "root-helper": true, "backup restore-host": true}

// commandLines returns every command line of the tree that does something: each command without
// subcommands and each acting group. Help and completion are the framework's own.
func commandLines(t *testing.T) map[string]bool {
	t.Helper()
	root, _, _, err := newRoot()
	if err != nil {
		t.Fatal(err)
	}
	lines := map[string]bool{}
	groups := map[string]bool{}
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		line := strings.TrimPrefix(c.CommandPath(), root.Name()+" ")
		switch {
		case c == root:
		case c.Name() == "help" || c.Name() == "completion":
			return
		case !c.Runnable() && !c.HasSubCommands():
			// A help topic the kit registered; it has no action.
			return
		case !c.HasSubCommands():
			lines[line] = true
		case actingGroups[line]:
			lines[line] = true
			groups[line] = true
		}
		for _, s := range c.Commands() {
			walk(s)
		}
	}
	walk(root)
	for g := range actingGroups {
		if !groups[g] {
			t.Errorf("%q is listed as an acting group but is none", g)
		}
	}
	return lines
}

func TestEveryCommandLineHasAToolEntry(t *testing.T) {
	lines := commandLines(t)
	mapped := map[string]bool{}
	for _, e := range tools.All() {
		for _, line := range e.CLI {
			if !lines[line] {
				t.Errorf("entry %s names the command line %q, which does not exist", e.Name, line)
			}
			mapped[line] = true
		}
	}
	for line := range lines {
		_, excepted := notFunctions[line]
		switch {
		case excepted && mapped[line]:
			t.Errorf("%q is excepted but also has an entry", line)
		case !excepted && !mapped[line]:
			t.Errorf("the command line %q has no entry in the tool table", line)
		}
	}
	for line := range notFunctions {
		if !lines[line] {
			t.Errorf("the exception %q is not a command line any more", line)
		}
	}
}

func TestEveryChangingCommandLineTakesYes(t *testing.T) {
	root, _, _, err := newRoot()
	if err != nil {
		t.Fatal(err)
	}
	changing := changingLines()
	found := map[string]bool{}
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		line := strings.TrimPrefix(c.CommandPath(), root.Name()+" ")
		if changing[line] {
			found[line] = true
			if has := c.Flags().Lookup("yes") != nil; has == humanOnly[line] {
				t.Errorf("%q: has --yes = %v, human-only = %v", line, has, humanOnly[line])
			}
		}
		for _, s := range c.Commands() {
			walk(s)
		}
	}
	walk(root)
	for line := range changing {
		if !found[line] {
			t.Errorf("changing line %q is not in the tree", line)
		}
	}
}

func TestYesChangesNothingOnACommandWithoutAQuestion(t *testing.T) {
	startBound(t, okDeployer{})
	settle(t)
	code, out, stderr := run(t, "stack", "unpin", "plain-stack", "--agent", "--yes", "--output", "json")
	if code != 0 || !strings.Contains(out, "plain-stack") {
		t.Fatalf("unpin --yes: %d %q %q", code, out, stderr)
	}
}

func TestYesDoesNotConfirmAChange(t *testing.T) {
	startGrantService(t)
	code, _, stderr := run(t, "grant", "add", "demo-admin", "stack.restart", "plain-stack", "--agent", "--yes")
	if code == 0 || !strings.Contains(stderr, "--confirm") {
		t.Fatalf("grant add --yes: %d %q", code, stderr)
	}
}
