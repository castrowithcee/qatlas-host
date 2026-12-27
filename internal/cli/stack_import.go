package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
	"github.com/castrowithcee/qatlas-host/internal/stackimport"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

const stackImportLong = "import runs the action stack.import as root and sets up the stack of an archive that 'qhost stack export' wrote on\n" +
	"another host. The stack gets a folder of its own, /srv/<stack> or the one of --folder, which the import makes: a local\n" +
	"source without a remote with the stack at its root, also when it was one of several stacks before. Give the folder\n" +
	"the name of the stack unless its compose files or .env set one, or the stack does not find its volumes.\n" +
	"With --into the stack joins a source that exists, named by its id or folder, as a new folder with\n" +
	"the name of the stack. The folder and the settings file get one commit, named after you, which is pushed when the\n" +
	"source has a remote; the preview says so. The files that were versioned on the old host are versioned again, but not\n" +
	"data, secrets.env or the file of a secret. The blocks of 'qhost source move' apply as well: the source is one root\n" +
	"stack or cannot be read, the folder or the settings file is there already, the name is taken or would change, .env\n" +
	"holds secret-like keys and the source has a remote, an absolute path into the old folder. A stack that was the whole\n" +
	"folder of its source can only be imported as a source of its own. The import also stops before it makes anything when\n" +
	"the remote cannot be fetched, a merge is open in the source, or its .gitignore leaves the stack out.\n" +
	"The passphrase of the archive is asked at the terminal without showing it; --passphrase-stdin reads it from standard\n" +
	"input. It is in no argument, journal or log.\n" +
	"The command first reads the whole archive and shows a preview; nothing of the data is written to disk for it. Anyone\n" +
	"can make an archive, and its stack runs with the rights its compose files ask for: the preview names privileged\n" +
	"services, the socket of the container engine, every folder of this host that a container mounts (also through a link\n" +
	"of the archive), devices, capabilities, the commands of the settings, the images, the data, the dumps and what could\n" +
	"not be checked. It lists as a block what stands against the import: a name, a Compose project, a volume or a folder\n" +
	"that is there already, an overlap with a source of any engine, an image that does not exist for the architecture of\n" +
	"this host, a port the stack publishes that is taken, also one on loopback, a stack qhost cannot read, or too little\n" +
	"space (the data may take half of the free space, because it is unpacked first and then copied). --plan shows only the\n" +
	"preview and changes nothing, with --output json as an object.\n" +
	"After the preview a terminal is asked once; scripts give --confirm and --yes instead. Without both, where\n" +
	"nobody can answer, it changes nothing (exit code 2).\n" +
	"The import then unpacks the archive into a private folder and checks that it is the file of the preview, copies the\n" +
	"stack folder with the owners as numbers and the modes (setuid and setgid are dropped), sets secrets.env to 0600 for\n" +
	"root, creates and fills the named volumes, commits the files that define the stack, pulls the images, loads the dumps\n" +
	"into the databases, starts the stack and waits for its first run. ACLs and other extended attributes do not move, but for\n" +
	"the ACLs between rootless engines. The\n" +
	"output of a backup command is not loaded. Webhooks, grants, registry logins and external networks and volumes are not\n" +
	"set up; a stack whose HTTP check needs a route counts as imported once it runs.\n" +
	"A service that gets a route joins the network with the proxy before the first run. Once the stack runs, the import adds\n" +
	"the routes of the old host (route.add) and opens its ports (firewall.open), each as a change of its own that 'qhost host\n" +
	"undo' takes back. The preview says for each whether it is set up, there already, a conflict or not possible, with the command\n" +
	"to do it by hand: a domain that is taken in 'qhost route list' or by labels, a host without the proxy of a recipe, a\n" +
	"firewall qhost does not lead, an archive without the port of the route. Only tcp ports that the firewall of the old host\n" +
	"had open and that the compose files publish are opened, with the reason of the old host. For a certificate of Let's\n" +
	"Encrypt the preview looks up where the DNS record of the domain points: the certificate succeeds only once it points to\n" +
	"this host, and qhost sets no DNS record. A route or port that fails, or an interrupt meanwhile, does not take the import\n" +
	"back: the command names what is not set up and why, as setup in the result.\n" +
	"If a step before that fails or you interrupt it, the import takes back everything it made, with the images it pulled,\n" +
	"and says that nothing is left or names exactly what is and how to remove it. The archive and the old host never change. In a\n" +
	"source of --into it reverts its commit with another one, pushed as well, and names both; the source, its other stacks\n" +
	"and commits of others stay. When the remote refuses the push, there is no commit.\n" +
	"After a kill -9 or a power cut half of the import can be left: run 'sudo qhost stack remove <stack>', then\n" +
	"'sudo qhost source remove <folder>', delete the folder, and remove left volumes with 'docker volume rm'; the next\n" +
	"import empties the private folder /var/lib/qhost-host/import. After --into leave the source and its folder as they are,\n" +
	"and delete the hidden folder .qhost-import in the source if it is there.\n" +
	"The import needs Docker and the deploy service of the system engine. --enable-deploy sets the service up first when it\n" +
	"is missing and turns the area deploy on; both stay when the import is taken back, and the conflicts with stacks and\n" +
	"volumes are then checked right after that. An agent cannot run the import. See 'qhost help stack-move'.\n" +
	stackImportRootless

const stackImportRootless = "A stack that ran in a rootless engine goes only into a rootless engine, one of the system engine only into the system\n" +
	"engine. --engine rootless:<user> names the engine; without it the import takes the only rootless engine of the host that\n" +
	"has a deploy service, and the one that has the source of --into, and the preview shows it. With several it asks for the\n" +
	"option, with none it says how to set one up; --enable-deploy sets up nothing for a rootless engine.\n" +
	"The archive names the range of the old engine. Every owner, also in the named entries of ACLs, gets the number it has in\n" +
	"the range of the engine here; a number outside the old range, or one the range here has no place for, is a block with an\n" +
	"example, before anything is made. The folder belongs to the user of the engine. /srv/<stack> is made by root; a --folder\n" +
	"that user could make, such as one in the home directory, is made with the rights of the engine. Root itself never writes\n" +
	"or deletes in the folder and the volumes, also not when the import is taken back: a process with the rights of the engine\n" +
	"does, and Docker is asked as its user. The reverse proxy reaches such a stack only through a port of the host, so routes\n" +
	"are only named with their command, and a port below 1024 is named when the host does not let users listen on it. 'qhost\n" +
	"stack remove' does not take stacks of a rootless engine: after a kill -9 remove what is left as that user with 'docker\n" +
	"compose -p <stack> down -v', then run 'sudo qhost source remove <folder>' and delete the folder."

type stackImportFlags struct {
	folder, into, engine    string
	enable, stdin, planOnly bool
}

func newStackImportCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var f stackImportFlags
	cmd := &cobra.Command{
		Use:   "import <file" + stackarchive.Suffix + "> [--folder <dir> | --into <source>] [--engine <engine>] [--enable-deploy]",
		Short: "Set up a stack from an encrypted archive of another host, after a preview (needs root)",
		Long:  stackImportLong,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageFailure("import takes exactly one argument, the archive of the stack", "Run 'sudo qhost stack import <file"+stackarchive.Suffix+">'.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			return runStackImport(c, program, gate, secrets, args[0], f)
		},
	}
	cmd.Flags().StringVar(&f.folder, "folder", "", "folder the import makes for the stack; /srv/<stack> without it")
	cmd.Flags().StringVar(&f.into, "into", "", "id or folder of a source the stack joins as a new folder, instead of a source of its own")
	cmd.Flags().StringVar(&f.engine, "engine", "", "Docker engine the stack goes into: "+engineIDs+" (default: the kind it ran in, for a rootless one the only instance)")
	cmd.Flags().BoolVar(&f.enable, "enable-deploy", false, "on a host without a deploy service of the system engine: set it up first and turn the area deploy on, as part of the import")
	cmd.Flags().BoolVar(&f.stdin, "passphrase-stdin", false, "read the passphrase of the archive from standard input")
	cmd.Flags().BoolVar(&f.planOnly, "plan", false, "show the preview and change nothing")
	gate = program.AddGate(cmd, cobracli.Gates{Question: true, Change: true})
	return cmd
}

// readImportPreview reads the preview of an import; tests replace it.
var readImportPreview = previewImport

func runStackImport(c *cobra.Command, program *cobracli.Program, gate *cobracli.Gate, secrets *redact.Redactor, name string, f stackImportFlags) error {
	if err := requireRoot("stack import"); err != nil {
		return err
	}
	if program.Agent() {
		return &cli.Failure{Code: output.CodePermission, Message: "a stack is imported by a person, who decides what the archive may do on this host",
			NextStep: "Ask the person who runs the host to run 'sudo qhost stack import'."}
	}
	if err := f.resolveInto(c.Context()); err != nil {
		return err
	}
	file, err := filepath.Abs(name)
	if err != nil {
		return err
	}
	passphrase, err := importPassphrase(c, f.stdin)
	if err != nil {
		return err
	}
	secrets.Add(passphrase)
	_, _ = fmt.Fprintln(c.ErrOrStderr(), "Reading and checking the archive ...")
	p, err := readImportPreview(c.Context(), stackimport.Options{File: file, Passphrase: passphrase, Folder: f.folder, Into: f.into, Engine: importEngine(c.Context(), f.engine)})
	if err != nil {
		return importUnreadable(err)
	}
	if f.planOnly {
		return showImportPlan(c, program, p)
	}
	_, _ = fmt.Fprintln(c.ErrOrStderr(), importText(p))
	if p.Blocked() {
		return &cli.Failure{Code: codeChangeRefused, Message: refusedImport(p, p.HostChecked).Error(), NextStep: "Resolve what the preview names first, then run the command again."}
	}
	if !p.HostChecked && p.Rootless() {
		return &cli.Failure{Code: codeChangeRefused, Message: "the import needs the deploy service of the engine " + p.Engine + ", which does not answer; nothing was changed",
			NextStep: "Run 'qhost doctor' to find the cause, then run the command again."}
	}
	if !p.HostChecked && !f.enable {
		return &cli.Failure{Code: codeChangeRefused, Message: "the import needs the deploy service of the system engine, which does not answer; nothing was changed",
			NextStep: "If it is not set up, run the command again with --enable-deploy, which sets it up first; else start it with 'sudo systemctl start " + serviceAccount + "'."}
	}
	return applyStackImport(c, program, secrets, clitext.ConsentOf(program, gate), p, passphrase, f.enable)
}

// applyStackImport runs the import of an archive that was read and shown.
func applyStackImport(c *cobra.Command, program *cobracli.Program, secrets *redact.Redactor, yes clitext.Consent, p stackimport.Preview, passphrase string, enable bool) error {
	action := append([]string{hostchange.ActionStackImport}, p.ActionArgs(enable)...)
	if !yes.Given() && !yes.Asks() {
		return applyChange(c, program, secrets, yes, hostChange{args: action})
	}
	input, err := json.Marshal(hostchange.StackImportInput{Passphrase: passphrase})
	if err != nil {
		return err
	}
	var done []hostchange.StackImportSetup
	c.SetContext(hostchange.WithStackImportSetup(c.Context(), &done))
	return applyChange(c, program, secrets, yes, hostChange{args: action, question: importQuestion(c, p), secret: input, fields: func() []output.Field {
		return []output.Field{{Name: "stack", Value: p.Stack}, {Name: "folder", Value: p.Folder}, {Name: "source", Value: cmp.Or(p.Into.Path, p.Folder)}, {Name: "engine", Value: p.Engine}, importSetupField(program.Format(), done)}
	}})
}

// importQuestion is what the person confirms; with a deploy service to ask it names the limits the stack goes over.
func importQuestion(c *cobra.Command, p stackimport.Preview) string {
	question := "Import the stack " + p.Stack + " and let it do on this host what the preview lists?"
	if !p.HostChecked {
		return question
	}
	t, err := folders.namedEngine(p.Engine)
	if err != nil {
		return question
	}
	c.SetContext(withEngine(c.Context(), t))
	return questionWithOver(c, question, 1)
}

func importUnreadable(err error) error {
	next := "Check the file and bring it from the old host again if it is damaged."
	if errors.Is(err, stackarchive.ErrPassphrase) {
		next = "Run the command again with the passphrase that 'qhost stack export' showed."
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: "the archive cannot be imported: " + err.Error() + "; nothing was changed", NextStep: next, Cause: err}
}

// importPassphrase reads the passphrase of the archive, at a terminal without echo.
func importPassphrase(c *cobra.Command, stdin bool) (string, error) {
	in := stdinStream()
	term, _ := in.(*os.File)
	atTerminal := term != nil && isTerminal(term)
	switch {
	case stdin && atTerminal:
		return "", usageFailure("--passphrase-stdin reads standard input, which is a terminal", "Leave the option out to type the passphrase without showing it.")
	case !stdin && !atTerminal:
		return "", usageFailure("the passphrase of the archive is asked at a terminal, and none is attached", "Pipe it on standard input with --passphrase-stdin.")
	case atTerminal:
		text, err := askHidden(c, term, "Passphrase of the archive")
		return strings.TrimSpace(text), err
	}
	raw, err := io.ReadAll(io.LimitReader(in, 4<<10))
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return "", usageFailure("standard input holds no passphrase", "Pipe the passphrase of the archive on standard input.")
	}
	return text, nil
}

// showImportPlan prints the preview on standard output: as one object for a script, as text for a person.
func showImportPlan(c *cobra.Command, program *cobracli.Program, p stackimport.Preview) error {
	if !structuredFormat(program.Format()) {
		_, err := fmt.Fprintln(c.OutOrStdout(), importText(p))
		return err
	}
	o, err := orderedObject(p)
	if err != nil {
		return err
	}
	o.Fields = append([]output.Field{{Name: "can_import", Value: p.CanImport()}, {Name: "blocked", Value: p.Blocked()}}, o.Fields...)
	return output.Encode(c.OutOrStdout(), program.Format(), o)
}

var _ tui.StackImportBackend = (*engineBackend)(nil)

// StackImportPreview is the preview of 'qhost stack import' for the user of the interface, who needs the right to read
// the file. An empty folder is /srv/<stack>; into, when set, is the id or the folder of the source the stack joins, and
// folder must be empty then. The engine the interface named for ctx is the one of --engine. The import itself is the
// action stack.import.
func (b *engineBackend) StackImportPreview(ctx context.Context, file, passphrase, folder, into string) (p stackimport.Preview, err error) {
	engine := tui.EngineOf(ctx)
	if into != "" {
		if into, engine, err = importSource(ctx, into, engine); err != nil {
			return p, err
		}
	}
	return previewImport(ctx, stackimport.Options{File: file, Passphrase: passphrase, Folder: folder, Into: into, Engine: importEngine(ctx, engine)})
}
