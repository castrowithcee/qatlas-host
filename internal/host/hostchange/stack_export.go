package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

const (
	// ActionStackExport writes a stack into an encrypted archive for the move to another host: <stack> <file>
	// [keep-running | recipient=<key>] [engine=rootless:<user>], without an engine one of the system engine. A recipient
	// makes it the export of a handover (stack_handover.go). Its secret input is StackExportInput. It puts the secrets and
	// the data of the stack into one file, so it cannot be proposed.
	ActionStackExport = "stack.export"

	// StackExportKeepRunning is the argument that leaves the stack running.
	StackExportKeepRunning = "keep-running"

	// StackExportEngine begins the argument that names the rootless engine of the stack.
	StackExportEngine = "engine="

	// DeployExportDir holds the dumps of an export until the archive is written, a folder per stack.
	DeployExportDir = deployStateDir + "/export"

	// StackArchiveSuffix ends the name of every archive of a stack (the one of the package stackarchive, which the host
	// part cannot import; a test of the command surface holds them together).
	StackArchiveSuffix = ".tar.age"

	stepStackExport       = "stack-export"
	stackExportStop       = "stop"
	stackExportPassphrase = "<passphrase>"
	dockerDir             = "/var/lib/docker"
)

// stackPassphrase is the form of the passphrases qhost makes: 160 random bits (backuptarget.NewKey).
var stackPassphrase = regexp.MustCompile(`^([a-z2-7]{4}-){7}[a-z2-7]{4}$`)

var stackExportPreview = []byte(`{"passphrase":"prev-iewo-nlyp-assp-hras-efor-apla-nnnn","confirm":"nnnn","receipt":"` + strings.Repeat("0", 64) + `"}`)

// StackExportInput is the secret input of stack.export: the passphrase made by NewStackPassphrase and the last group of
// it, which the person typed back to confirm that it is saved. The export of a handover takes only Receipt, the random value
// its archive gets.
type StackExportInput struct {
	Passphrase string `json:"passphrase,omitempty"`
	Confirm    string `json:"confirm,omitempty"`
	Receipt    string `json:"receipt,omitempty"`
}

// NewStackPassphrase makes the passphrase of an archive. Whoever runs the action shows it once; nothing keeps it.
func NewStackPassphrase() (string, error) { return backuptarget.NewKey() }

// StackExportRequest is one export as the deploy service needs it.
type StackExportRequest struct {
	Stack, File string
	KeepRunning bool
	// Recipient is the public key of the other host of a handover, empty for an archive with a passphrase.
	Recipient string
	// Engine is the rootless engine of the stack, empty for the system engine, and Rootless what StackExporter.Engine
	// found of it.
	Engine   string
	Rootless *RootlessEngine
}

// StartCommand is the command that starts the stack again, in quotes.
func (r StackExportRequest) StartCommand() string {
	if r.Engine == "" {
		return "'sudo qhost stack start " + r.Stack + "'"
	}
	return "'sudo qhost stack start " + r.Stack + " --engine " + r.Engine + "'"
}

// dumps is the folder the deploy service leaves the dumps in.
func (r StackExportRequest) dumps() string {
	if r.Rootless == nil {
		return path.Join(DeployExportDir, r.Stack)
	}
	return path.Join(rootlessState(r.Rootless.User), path.Base(DeployExportDir), r.Stack)
}

// StackExportParts is a prepared stack.
type StackExportParts struct {
	// Running says the stack ran before, so a failed export starts it again.
	Running bool
	// Commit is the commit the source is at.
	Commit string
	// Source, Volumes and Dumps are the folders root reads: the source of the stack, its volumes and the dumps.
	Source  string
	Volumes []StackVolume
	Dumps   string
	// Write writes the archive into w, encrypted with the passphrase; Verify opens the finished archive and reads it to
	// its end. For a handover Write takes the receipt instead and encrypts for the recipient.
	Write  func(ctx context.Context, w io.Writer, secret string) error
	Verify func(r io.Reader, passphrase string) error
	// Archive opens the archive of a handover with the os flags flag, nil without one.
	Archive func(flag int) (*os.File, error)
}

// StackExporter is what the export asks of the deploy service of the engine of the stack.
type StackExporter interface {
	// Engine is StackImporter.Engine.
	Engine(ctx context.Context, engine string) (context.Context, *RootlessEngine, error)
	// Check refuses an export that Prepare would refuse and changes nothing. For a rootless engine it also looks at the
	// owner of every file.
	Check(ctx context.Context, r StackExportRequest) error
	// Prepare dumps the databases and, unless the stack keeps running, stops it. After an error the stack is as it was.
	Prepare(ctx context.Context, r StackExportRequest) (StackExportParts, error)
	// Finish checks that the stack is as Prepare left it and removes the dumps.
	Finish(ctx context.Context, r StackExportRequest, commit string) error
	// Abort removes the dumps and, with start, starts the stack again.
	Abort(ctx context.Context, stack string, start bool) error
}

type noStackExport struct{}

func (noStackExport) Engine(ctx context.Context, _ string) (context.Context, *RootlessEngine, error) {
	return ctx, nil, errNoStackService
}
func (noStackExport) Check(context.Context, StackExportRequest) error { return errNoStackService }
func (noStackExport) Prepare(context.Context, StackExportRequest) (StackExportParts, error) {
	return StackExportParts{}, errNoStackService
}
func (noStackExport) Finish(context.Context, StackExportRequest, string) error {
	return errNoStackService
}
func (noStackExport) Abort(context.Context, string, bool) error { return errNoStackService }

var stackExport StackExporter = noStackExport{}

// SetStackExport connects the export of a stack to the deploy service; the command line does it at start.
func SetStackExport(s StackExporter) { stackExport = s }

func registerStackExportAction(r *Registry) error {
	return r.Register(Definition{ID: ActionStackExport, WantsSecret: true, LooksWithoutSecret: true, PreviewSecret: stackExportPreview, Plan: planStackExport})
}

func parseStackExport(args []string) (StackExportRequest, error) {
	bad := Argf("%s takes the stack, the file to write, at most %s and at most %s%s<user>", ActionStackExport, StackExportKeepRunning, StackExportEngine, RootlessPrefix)
	if len(args) < 2 {
		return StackExportRequest{}, bad
	}
	r := StackExportRequest{Stack: args[0], File: args[1]}
	for _, x := range args[2:] {
		engine, isEngine := strings.CutPrefix(x, StackExportEngine)
		recipient, isRecipient := strings.CutPrefix(x, StackExportRecipient)
		switch {
		case isEngine && r.Engine == "":
			if err := checkRootlessID(engine); err != nil {
				return r, err
			}
			r.Engine = engine
		case x == StackExportKeepRunning && !r.KeepRunning && r.Recipient == "":
			r.KeepRunning = true
		case isRecipient && stackRecipient.MatchString(recipient) && r.Recipient == "" && !r.KeepRunning:
			r.Recipient = recipient
		default:
			return r, bad
		}
	}
	if !restoreStack.MatchString(r.Stack) {
		return r, Argf("%s is not the name of a stack", r.Stack)
	}
	return r, r.checkFile()
}

func (r StackExportRequest) checkFile() error {
	if r.Recipient != "" {
		return checkHandoverFile(r.File)
	}
	return checkStackArchiveFile(r.File)
}

// secret reads the secret of the archive from the input of the action: the passphrase, or the receipt of a handover.
func (r StackExportRequest) secret(input []byte) (string, error) {
	var in StackExportInput
	if err := json.Unmarshal(input, &in); r.Recipient != "" {
		if err != nil || !stackReceipt.MatchString(in.Receipt) {
			return "", Argf(`the input is JSON {"receipt": "..."} with the receipt of the handover`)
		}
		return in.Receipt, nil
	} else if err != nil || !stackPassphrase.MatchString(in.Passphrase) {
		return "", Argf(`the input is JSON {"passphrase": "...", "confirm": "..."} with a passphrase made by qhost: 8 groups of 4 lowercase letters and digits`)
	}
	if in.Confirm != backuptarget.ConfirmPart(in.Passphrase) {
		return "", Argf("the passphrase was not confirmed as saved, so nothing is exported: type its last group to confirm it")
	}
	return in.Passphrase, nil
}

func checkStackArchiveFile(file string) error {
	if base := path.Base(file); !strings.HasSuffix(base, StackArchiveSuffix) || base == StackArchiveSuffix {
		return Argf("name the file with the suffix %s", StackArchiveSuffix)
	}
	if err := checkArchiveFile(file); err != nil {
		return err
	}
	for _, dir := range []string{dockerDir, deployStateDir} {
		if lexicallyUnder(dir, file) {
			return Refusef("%s lies in %s, which holds data of Docker or of the deploy service; name a file elsewhere", file, dir)
		}
	}
	return nil
}

func planStackExport(args []string, input []byte) (Plan, error) {
	r, err := parseStackExport(args)
	if err != nil {
		return Plan{}, err
	}
	secret, err := r.secret(input)
	if err != nil {
		return Plan{}, err
	}
	how, label := stackExportStop, stackExportPassphrase
	undone := "the archive stays where it is; delete it by hand when it is no longer needed, and start a stopped stack with " + r.StartCommand()
	switch {
	case r.KeepRunning:
		how = StackExportKeepRunning
	case r.Recipient != "":
		how, label = StackExportRecipient+r.Recipient, stackExportReceipt
		undone = "the end of the handover starts the stack again and deletes the archive"
	}
	commands := func(uid string) []Command {
		argv := []string{stepStackExport, uid, how, r.Stack, r.File}
		if r.Engine != "" {
			argv = append(argv, r.Engine)
		}
		return []Command{{Argv: argv, Builtin: true, Secret: []byte(secret), SecretLabel: label}}
	}
	return Plan{
		Sentence: stackExportSentence(r),
		Commands: commands(exportUIDPreview),
		Redact:   [][]byte{[]byte(secret)},
		Resolve: func(ctx context.Context) ([]Command, error) {
			return commands(exportUIDMark + strconv.Itoa(ActingUID(ctx))), nil
		},
		NotReversible: undone,
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			check := checkExportFile(r.File)
			if r.Recipient != "" {
				check = needsHandover(ctx)
			}
			if check != nil {
				return nil, check
			}
			ctx, err := r.reach(ctx)
			if err == nil {
				err = stackExport.Check(ctx, r)
			}
			if err != nil {
				return nil, Refusef("%v", err)
			}
			return nil, nil
		},
	}, nil
}

// reach returns ctx for the deploy service of the engine of the stack and notes a rootless engine.
func (r *StackExportRequest) reach(ctx context.Context) (context.Context, error) {
	if r.Engine == "" {
		return ctx, nil
	}
	var err error
	if ctx, r.Rootless, err = stackExport.Engine(ctx, r.Engine); err == nil && r.Rootless == nil {
		err = fmt.Errorf("%s is no rootless engine", r.Engine)
	}
	return ctx, err
}

func stackExportSentence(r StackExportRequest) string {
	if r.Recipient != "" {
		return handoverExportSentence(r)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Export the stack %s into the new file %s, to move it to another host. ", r.Stack, r.File)
	if r.Engine != "" {
		fmt.Fprintf(&b, "It runs in the rootless engine %s. The archive names the range of its user and group IDs, so that the files get the right owners in a rootless engine of the other host, the only kind it goes into. "+
			"Every file must belong to that range: one of another account of this host ends the export with its name before anything stops, and no link is followed. ", r.Engine)
	}
	if r.KeepRunning {
		b.WriteString("The stack keeps running: its databases are dumped, then its files are read while it may write, so the files in the archive need not fit together. " +
			"Without " + StackExportKeepRunning + " the stack stands still meanwhile. ")
	} else {
		b.WriteString("The deploy service first stops everything of the stack but its databases, dumps the databases and then stops them too, so that all data fits together. " +
			"The stack stays stopped afterwards, so that nothing is written that the archive lacks; " + r.StartCommand() + " starts it again. " +
			"If a step fails, the stack starts again when it ran before. ")
	}
	b.WriteString("The archive holds the whole stack folder with secrets.env and the data folders, the settings of the stack, its named volumes, the dumps, and a list of its images, routes and ports. " +
		"It is encrypted with a passphrase that is shown only once: nobody can open the file without it, and qhost keeps it nowhere and cannot show it again. " +
		"The file gets the mode 0600 and the user that ran sudo as its owner, appears under its name only when it is complete and was read back, and never replaces a file or follows a link.")
	return b.String()
}

// parseExportStep reads the arguments of the step: the owner (uid=<n>), stop, keep-running or the recipient of a handover,
// the stack, the file and the rootless engine, if it is one.
func parseExportStep(c Command) (uid int, r StackExportRequest, ok bool) {
	if len(c.Argv) < 5 || len(c.Argv) > 6 || !strings.HasPrefix(c.Argv[1], exportUIDMark) {
		return 0, r, false
	}
	recipient, isRecipient := strings.CutPrefix(c.Argv[2], StackExportRecipient)
	if isRecipient != stackRecipient.MatchString(recipient) || !isRecipient && !slices.Contains([]string{stackExportStop, StackExportKeepRunning}, c.Argv[2]) {
		return 0, r, false
	}
	uid, err := strconv.Atoi(strings.TrimPrefix(c.Argv[1], exportUIDMark))
	r = StackExportRequest{Stack: c.Argv[3], File: c.Argv[4], KeepRunning: c.Argv[2] == StackExportKeepRunning}
	if isRecipient {
		r.Recipient = recipient
	}
	if len(c.Argv) == 6 {
		if r.Engine = c.Argv[5]; checkRootlessID(r.Engine) != nil {
			return 0, r, false
		}
	}
	return uid, r, err == nil && uid >= 0 && restoreStack.MatchString(r.Stack) && r.checkFile() == nil && len(c.Secret) > 0
}

// runStackExportStep prepares the stack, writes the archive and reads it back. Whatever fails after the stop, the stack
// starts again when it ran before; that holds for an interrupt, too, which is why the signals are caught.
func runStackExportStep(ctx context.Context, c Command) (err error) {
	uid, r, ok := parseExportStep(c)
	if !ok {
		return fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	}
	signals, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	ctx, cancel := context.WithTimeout(signals, stackDataTimeout)
	defer cancel()
	restored(ctx, true)
	if err := ctx.Err(); err != nil {
		return err
	}
	if ctx, err = r.reach(ctx); err != nil {
		return err
	}
	restored(ctx, false)
	// The preparation ends on its own and then says how the stack was, which an interrupted call would not.
	parts, err := stackExport.Prepare(context.WithoutCancel(ctx), r)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			var back bool
			back, err = abortStackExport(ctx, r, parts.Running && !r.KeepRunning, err)
			restored(ctx, back)
		}
	}()
	if err := checkStackParts(r, parts); err != nil {
		return err
	}
	passphrase := string(c.Secret)
	if r.Recipient != "" {
		if err := writeHandover(ctx, parts, passphrase); err != nil {
			return err
		}
		return stackExport.Finish(ctx, r, parts.Commit)
	}
	return backuptarget.WriteExport(r.File, uid, func(w io.Writer) error { return parts.Write(ctx, w, passphrase) },
		func(name string) error {
			if err := readBack(name, passphrase, parts.Verify); err != nil {
				return fmt.Errorf("the finished archive cannot be read back: %w", err)
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			return stackExport.Finish(ctx, r, parts.Commit)
		})
}

// checkStackParts refuses folders that are not where the deploy service keeps them, since root reads them.
func checkStackParts(r StackExportRequest, p StackExportParts) error {
	volumes := dockerVolumes
	if r.Rootless != nil {
		volumes = r.Rootless.Volumes
	}
	for _, v := range p.Volumes {
		if !volumeName.MatchString(v.Name) || v.Mountpoint != path.Join(volumes, v.Name, "_data") {
			return fmt.Errorf("the volume %s does not lie in %s", v.Name, volumes)
		}
	}
	if p.Dumps != r.dumps() {
		return fmt.Errorf("the dumps do not lie in %s", path.Dir(r.dumps()))
	}
	return checkCleanPath(p.Source)
}

func readBack(name, passphrase string, verify func(io.Reader, string) error) error {
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return verify(f, passphrase)
}

// abortStackExport puts the stack back after cause and says how it stands; back tells whether it is as it was.
func abortStackExport(ctx context.Context, r StackExportRequest, start bool, cause error) (back bool, err error) {
	if errors.Is(cause, context.Canceled) {
		cause = errors.New("the export was interrupted")
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stackCallTimeout)
	defer cancel()
	err = stackExport.Abort(ctx, r.Stack, start)
	switch {
	case err != nil && start:
		return false, fmt.Errorf("%w; the stack %s did not start again (%v): start it with %s", cause, r.Stack, err, r.StartCommand())
	case err != nil:
		return true, fmt.Errorf("%w; the dumps of the export could not be removed from %s: %v", cause, path.Dir(r.dumps()), err)
	case start:
		return true, fmt.Errorf("%w; the stack %s was started again", cause, r.Stack)
	}
	return true, cause
}
