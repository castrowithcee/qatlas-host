package cli

import (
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

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
	"github.com/castrowithcee/qatlas-host/internal/stackimport"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

const stackImportLong = "import runs the action stack.import as root and sets up the stack of an archive that 'qhost stack export' wrote on\n" +
	"another host. The stack gets a folder of its own, /srv/<stack> or the one of --folder, which the import makes: a local\n" +
	"source without a remote with the stack at its root, also when it was one of several stacks before. Give the folder\n" +
	"the name of the stack unless its compose files or .env set one, or the stack does not find its volumes.\n" +
	"The passphrase of the archive is asked at the terminal without showing it; --passphrase-stdin reads it from standard\n" +
	"input. It is in no argument, journal or log.\n" +
	"The command first reads the whole archive and shows a preview; nothing of the data is written to disk for it. Anyone\n" +
	"can make an archive, and its stack runs with the rights its compose files ask for: the preview names privileged\n" +
	"services, the socket of the container engine, every folder of this host that a container mounts (also through a link\n" +
	"of the archive), devices, capabilities, the commands of the settings, the images, the data, the dumps and what could\n" +
	"not be checked. It lists as a block what stands against the import: a name, a Compose project, a volume or a folder\n" +
	"that is there already, an overlap with a source of any engine, an image that does not exist for the architecture of\n" +
	"this host, a stack qhost cannot read, or too little space (the data may take half of the free space, because it is\n" +
	"unpacked first and then copied). --plan shows only the preview and changes nothing, with --output json as an object.\n" +
	"Without --confirm the command stops after the preview with exit code 2; with it a terminal is asked once more, and\n" +
	"--yes answers.\n" +
	"The import then unpacks the archive into a private folder and checks that it is the file of the preview, copies the\n" +
	"stack folder with the owners as numbers and the modes (setuid and setgid are dropped), sets secrets.env to 0600 for\n" +
	"root, creates and fills the named volumes, commits the files that define the stack, pulls the images, loads the dumps\n" +
	"into the databases, starts the stack and waits for its first run. ACLs and other extended attributes do not move. The\n" +
	"output of a backup command is not loaded. Routes, ports, webhooks, grants, registry logins and external networks and\n" +
	"volumes are not set up; a stack whose HTTP check needs a route counts as imported once it runs.\n" +
	"If a step fails or you interrupt the import, it takes back everything it made, with the images it pulled, and says\n" +
	"that nothing is left or names exactly what is and how to remove it. The archive and the old host never change.\n" +
	"After a kill -9 or a power cut half of the import can be left: run 'sudo qhost stack remove <stack>', then\n" +
	"'sudo qhost source remove <folder>', delete the folder, and remove left volumes with 'docker volume rm'; the next\n" +
	"import empties the private folder /var/lib/qhost-host/import.\n" +
	"The import needs Docker and the deploy service of the system engine. --enable-deploy sets the service up first when it\n" +
	"is missing and turns the area deploy on; both stay when the import is taken back, and the conflicts with stacks and\n" +
	"volumes are then checked right after that. An agent cannot run the import. See 'qhost help stack-move'."

type stackImportFlags struct {
	folder                  string
	enable, stdin, planOnly bool
}

func newStackImportCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var f stackImportFlags
	cmd := &cobra.Command{
		Use:   "import <file" + stackarchive.Suffix + "> [--folder <dir>] [--enable-deploy]",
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
	cmd.Flags().BoolVar(&f.enable, "enable-deploy", false, "on a host without a deploy service: set it up first and turn the area deploy on, as part of the import")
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
	p, err := readImportPreview(c.Context(), stackimport.Options{File: file, Passphrase: passphrase, Folder: f.folder})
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
	if !p.HostChecked && !f.enable {
		return &cli.Failure{Code: codeChangeRefused, Message: "the import needs the deploy service of the system engine, which does not answer; nothing was changed",
			NextStep: "If it is not set up, run the command again with --enable-deploy, which sets it up first; else start it with 'sudo systemctl start " + serviceAccount + "'."}
	}
	action := []string{hostchange.ActionStackImport, p.File, p.Folder, p.SHA256}
	if f.enable {
		action = append(action, hostchange.StackImportEnableDeploy)
	}
	if unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil }); unconfirmed != nil {
		return applyChange(c, program, secrets, action, 0, unconfirmed)
	}
	input, err := json.Marshal(hostchange.StackImportInput{Passphrase: passphrase})
	if err != nil {
		return err
	}
	return gate.Run(cobracli.Request{Question: "Import the stack " + p.Stack + " and let it do on this host what the preview lists?", Changes: true}, func() error {
		return applyChangeTo(c, program, secrets, action, 0, nil,
			changeRun{live: c.ErrOrStderr(), secret: input, fields: func() []output.Field {
				return []output.Field{{Name: "stack", Value: p.Stack}, {Name: "folder", Value: p.Folder}}
			}})
	})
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
// the file. An empty folder is /srv/<stack>. The import itself is the action stack.import.
func (b *engineBackend) StackImportPreview(ctx context.Context, file, passphrase, folder string) (stackimport.Preview, error) {
	return previewImport(ctx, stackimport.Options{File: file, Passphrase: passphrase, Folder: folder})
}
