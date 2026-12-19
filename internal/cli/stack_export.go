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
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/handover"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
	"github.com/castrowithcee/qatlas-host/internal/stackmove"
)

// newStackPassphrase makes the passphrase of an archive; tests replace it to know what to confirm.
var newStackPassphrase = hostchange.NewStackPassphrase

const stackExportLong = "export runs the action stack.export as root and writes a stack into one encrypted archive file, to move it to\n" +
	"another host: bring the file there yourself, for example with scp. The archive holds the whole stack\n" +
	"folder with secrets.env and the data folders (without .git), the settings of the stack, the content of its named\n" +
	"volumes, a fresh dump of each database qhost knows by its image, and a manifest with the commit, the images and\n" +
	"their fingerprints, the routes, the published ports with the reason of the firewall and the warnings of\n" +
	"'qhost stack move-check'. Sockets, pipes and devices are left out and named in the manifest.\n" +
	"The file is a tar encrypted with age and a passphrase. qhost makes the passphrase, shows it once at the terminal and\n" +
	"asks to type its last group: without that nothing happens. Nobody can open the file without it; qhost keeps it\n" +
	"nowhere, and no command shows it again. Name the file with the suffix " + stackarchive.Suffix + ". It is new, has the mode 0600 and the\n" +
	"user that ran sudo as its owner, gets its name only once it is complete and was read back, and never replaces a file\n" +
	"or follows a link. It must not lie in a source, a volume or a state folder.\n" +
	"The stack stops for the export: first everything but the databases, then, after their dumps, the databases too. It\n" +
	"stays stopped afterwards, so that the other host gets the last state; 'sudo qhost stack start <stack>' starts it\n" +
	"again. If the export fails or is interrupted, the stack starts again when it ran before. --keep-running leaves the\n" +
	"stack running: its databases are dumped, but the files in the archive need not fit together. A stack with the setting\n" +
	"backup.database command gets the output of its command in place of the dumps.\n" +
	"What 'qhost stack move-check' lists as a block refuses the export before anything stops, and so does a volume with a\n" +
	"driver or options of its own. The regular backup and the backups before updates are not touched. Without --confirm\n" +
	"the command stops at the sentence with exit code 2. An agent cannot run it.\n" +
	"The files of a stack of a rootless engine belong to numbers of the range of its user. The archive names that range and\n" +
	"keeps the ACLs, and it goes only into a rootless engine of the other host, where every owner gets the number it has\n" +
	"there. Root reads only what belongs to the range and follows no link on any level of a path: a file of another account\n" +
	"in the stack folder or a volume, also one of root, refuses the export with its name before anything stops. A route to a\n" +
	"port of the host that such a stack publishes is written into the archive, but the import only names it."

func newStackExportCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var keep bool
	var engine string
	cmd := &cobra.Command{
		Use:   "export <stack> <file" + stackarchive.Suffix + "> [--keep-running]",
		Short: "Write a stack with its data, secrets and dumps into an encrypted archive, to move it to another host (needs root)",
		Long:  stackExportLong,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 2 {
				return usageFailure("export takes a stack and the file to write", "Run 'sudo qhost stack export <stack> <file"+stackarchive.Suffix+">'.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("stack export"); err != nil {
				return err
			}
			if program.Agent() {
				return &cli.Failure{Code: output.CodePermission, Message: "a stack is exported by a person, who saves the passphrase of the archive",
					NextStep: "Ask the person who runs the host to run 'sudo qhost stack export'."}
			}
			file, err := filepath.Abs(args[1])
			if err != nil {
				return err
			}
			r := hostchange.StackExportRequest{Stack: args[0], File: file, KeepRunning: keep}
			t, err := folders.locate(c.Context(), c.ErrOrStderr(), engine, stackItem(r.Stack))
			if err != nil {
				return err
			}
			action := []string{hostchange.ActionStackExport, r.Stack, r.File}
			if keep {
				action = append(action, hostchange.StackExportKeepRunning)
			}
			if t.inst != nil {
				r.Engine = t.id()
				action = append(action, hostchange.StackExportEngine+r.Engine)
			}
			unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
			if unconfirmed != nil {
				return applyChange(c, program, secrets, action, 0, unconfirmed)
			}
			input, err := askStackPassphrase(c, r, secrets)
			if err != nil {
				return err
			}
			return applyChangeTo(c, program, secrets, action, 0, nil,
				changeRun{live: c.ErrOrStderr(), secret: input, fields: func() []output.Field { return nil }})
		},
	}
	cmd.Flags().BoolVar(&keep, "keep-running", false, "do not stop the stack; the files in the archive then need not fit together")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	addEngineFlag(cmd, &engine, stackEngineUsage, stackEngineNote)
	return cmd
}

// askStackPassphrase checks the export, so that nobody saves a passphrase for nothing, shows the passphrase and asks to
// type its last group. It returns the input of stack.export.
func askStackPassphrase(c *cobra.Command, r hostchange.StackExportRequest, secrets *redact.Redactor) ([]byte, error) {
	term, ok := stdinStream().(*os.File)
	if !ok || !isTerminal(term) {
		return nil, usageFailure("exporting a stack shows a passphrase to a person at a terminal, and none is attached",
			"Run the command at a terminal, for example over SSH.")
	}
	ctx, rootless, err := stepEngine(c.Context(), r.Engine)
	var parts control.StackExportParts
	if err == nil {
		r.Rootless = rootless
		parts, err = checkExport(ctx, r)
	}
	if err != nil {
		return nil, &cli.Failure{Code: output.CodeRuntime, Message: err.Error(), Cause: err,
			NextStep: "Nothing was changed. See 'qhost stack move-check " + r.Stack + "' for what blocks the export."}
	}
	passphrase, err := newStackPassphrase()
	if err != nil {
		return nil, changeFailed(err)
	}
	secrets.Add(passphrase)
	w := c.ErrOrStderr()
	for _, i := range parts.Check.Warnings {
		_, _ = fmt.Fprintf(w, "Note: %s\n", plainText(moveIssueText(i, false)))
	}
	_, _ = fmt.Fprintf(w, "\nThe passphrase of the archive of %s, shown only now:\n\n    %s\n\n", r.Stack, passphrase)
	_, _ = fmt.Fprint(w, "Save it apart from the file, for example in a password manager: the archive cannot be opened without it. qhost does\n"+
		"not keep it, and no command shows it again.\n")
	_, _ = fmt.Fprint(w, "Type the last group of the passphrase (after the last dash) to confirm that you saved it: ")
	in := hostchange.StackExportInput{Passphrase: passphrase, Confirm: strings.TrimSpace(readLine(term))}
	if in.Confirm != backuptarget.ConfirmPart(passphrase) {
		return nil, &cli.Failure{Code: output.CodeConfirmationDeclined, Message: "the passphrase was not confirmed; nothing was exported",
			NextStep: "Run the command again; it makes a new passphrase."}
	}
	return json.Marshal(in)
}

// prepareExport asks the deploy service of the engine of the stack to prepare the export or only to check it; tests replace it.
var prepareExport = func(ctx context.Context, r hostchange.StackExportRequest, checkOnly bool) (control.StackExportParts, error) {
	limit := control.StackExportTimeout + time.Minute
	if checkOnly {
		limit = remoteCallLimit
	}
	if r.Recipient != "" {
		r.File = ""
	}
	var res control.StackExportParts
	err := stackCall(ctx, limit, control.StackExportPrepareCommand,
		control.StackExportArgs{Stack: r.Stack, File: r.File, Handover: r.Recipient != "", KeepRunning: r.KeepRunning, CheckOnly: checkOnly}, &res)
	return res, err
}

// finishExport ends an export at the deploy service; tests replace it.
var finishExport = func(ctx context.Context, a control.StackExportFinishArgs) error {
	limit := remoteCallLimit
	if a.Start {
		limit = control.StackActionTimeout
	}
	return stackCall(ctx, limit, control.StackExportFinishCommand, a, &control.StackExportFinishArgs{})
}

// checkExport checks everything that can refuse the export and changes nothing. The deploy service of a rootless engine
// cannot read the files of its containers, so the check looks at the owner of every file itself.
func checkExport(ctx context.Context, r hostchange.StackExportRequest) (control.StackExportParts, error) {
	parts, err := prepareExport(ctx, r, true)
	if err == nil && r.Rootless != nil {
		content := exportContent(parts, r)
		content.Live = true // the stack still runs
		err = stackarchive.Check(ctx, content)
	}
	return parts, err
}

// stackExporter lets the export of a stack reach the deploy service of its engine.
type stackExporter struct{}

func init() { hostchange.SetStackExport(stackExporter{}) }

func (stackExporter) Check(ctx context.Context, r hostchange.StackExportRequest) error {
	_, err := checkExport(ctx, r)
	return err
}

func (e stackExporter) Prepare(ctx context.Context, r hostchange.StackExportRequest) (hostchange.StackExportParts, error) {
	before, err := checkExport(ctx, r)
	if err != nil {
		return hostchange.StackExportParts{}, err
	}
	res, err := prepareExport(ctx, r, false)
	var answered *control.Error
	if err != nil && !errors.As(err, &answered) && before.Running && !r.KeepRunning {
		// Without an answer the service may have stopped the stack and not started it again.
		if aerr := e.Abort(ctx, r.Stack, true); aerr != nil {
			err = fmt.Errorf("%w; the stack may be stopped and could not be started again (%v): start it with %s", err, aerr, r.StartCommand())
		}
	}
	if err != nil {
		return hostchange.StackExportParts{}, err
	}
	res.Check = stackmove.System(readHooks).Add(res.Check)
	content := exportContent(res, r)
	out := hostchange.StackExportParts{Running: res.Running, Commit: res.Commit, Source: res.Source, Dumps: res.DumpDir,
		Write: func(ctx context.Context, w io.Writer, passphrase string) error {
			return stackarchive.Write(ctx, w, passphrase, content)
		},
		Verify: func(r io.Reader, passphrase string) error {
			_, err := stackarchive.Decrypt(io.Discard, r, passphrase)
			return err
		}}
	if r.Recipient != "" {
		out.Archive = func(flag int) (*os.File, error) { return handover.OpenArchive(filepath.Dir(r.File), flag) }
		out.Write = func(ctx context.Context, w io.Writer, receipt string) error {
			content.Manifest.Receipt = receipt
			return stackarchive.WriteFor(ctx, w, r.Recipient, content)
		}
	}
	for _, v := range res.Volumes {
		if !v.Missing {
			out.Volumes = append(out.Volumes, hostchange.StackVolume{Name: v.Name, Mountpoint: v.Mountpoint})
		}
	}
	return out, nil
}

func (stackExporter) Finish(ctx context.Context, r hostchange.StackExportRequest, commit string) error {
	return finishExport(ctx, control.StackExportFinishArgs{Stack: r.Stack, Commit: commit, KeepRunning: r.KeepRunning})
}

func (stackExporter) Abort(ctx context.Context, stack string, start bool) error {
	if !start {
		return finishExport(ctx, control.StackExportFinishArgs{Stack: stack})
	}
	return whenReady(ctx, func() error { return finishExport(ctx, control.StackExportFinishArgs{Stack: stack, Start: true}) })
}

// exportContent turns the answer of the deploy service, completed with what the host knows, into the content of the
// archive. The manifest has types of its own, so a change of the channel never changes the format.
func exportContent(p control.StackExportParts, r hostchange.StackExportRequest) stackarchive.Content {
	m := stackarchive.Manifest{
		Version: version, Created: time.Now().UTC().Truncate(time.Second), Stack: r.Stack, Project: r.Stack, Commit: p.Commit,
		Engine: p.Check.Engine, Architecture: p.Architecture, Stopped: !r.KeepRunning, Versioned: nonNil(p.Versioned), Folders: nonNil(p.Folders),
		Images: []stackarchive.Image{}, Volumes: []stackarchive.Volume{}, Dumps: []stackarchive.Dump{}, Routes: []stackarchive.Route{},
		Ports: []stackarchive.Port{}, Warnings: []stackarchive.Issue{}, NotChecked: []stackarchive.Issue{},
	}
	for _, i := range p.Images {
		m.Images = append(m.Images, stackarchive.Image(i))
	}
	volumes := map[string]string{}
	for _, v := range p.Volumes {
		m.Volumes = append(m.Volumes, stackarchive.Volume{Key: v.Key, Name: v.Name, Missing: v.Missing})
		if !v.Missing {
			volumes[v.Key] = v.Mountpoint
		}
	}
	for _, d := range p.Dumps {
		m.Dumps = append(m.Dumps, stackarchive.Dump{Service: d.Service, Kind: d.Kind, File: d.File, Skipped: d.Error})
	}
	for _, x := range p.Check.Routes {
		m.Routes = append(m.Routes, stackarchive.Route(x))
	}
	for _, x := range p.Check.Ports {
		m.Ports = append(m.Ports, stackarchive.Port(x))
	}
	// A block that is left has a condition: it does not stop the export but a way to import.
	for _, i := range append(p.Check.Blocks, p.Check.Warnings...) {
		m.Warnings = append(m.Warnings, stackarchive.Issue{Code: i.Code, Reason: i.Reason, Condition: i.Condition, Items: i.Items})
	}
	for _, n := range p.Check.NotChecked {
		m.NotChecked = append(m.NotChecked, stackarchive.Issue{Code: n.What, Reason: n.Reason})
	}
	c := stackarchive.Content{Manifest: m, Source: p.Source, StackDir: p.Folder, Settings: p.Settings, Volumes: volumes, Dumps: p.DumpDir, Live: r.KeepRunning}
	if r.Rootless != nil {
		c.Rootless, c.Manifest.Engine = &r.Rootless.IDs, r.Engine
	}
	return c
}
