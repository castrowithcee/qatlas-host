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
	// ActionStackExport writes a stack of the system engine into an encrypted archive for the move to another host:
	// <stack> <file> [keep-running]. Its secret input is StackExportInput. It puts the secrets and the data of the stack
	// into one file, so it cannot be proposed.
	ActionStackExport = "stack.export"

	// StackExportKeepRunning is the argument that leaves the stack running.
	StackExportKeepRunning = "keep-running"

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

var stackExportPreview = []byte(`{"passphrase":"prev-iewo-nlyp-assp-hras-efor-apla-nnnn","confirm":"nnnn"}`)

// StackExportInput is the secret input of stack.export: the passphrase made by NewStackPassphrase and the last group of
// it, which the person typed back to confirm that it is saved.
type StackExportInput struct {
	Passphrase string `json:"passphrase"`
	Confirm    string `json:"confirm"`
}

// NewStackPassphrase makes the passphrase of an archive. Whoever runs the action shows it once; nothing keeps it.
func NewStackPassphrase() (string, error) { return backuptarget.NewKey() }

// StackExportRequest is one export as the deploy service needs it.
type StackExportRequest struct {
	Stack, File string
	KeepRunning bool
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
	// its end.
	Write  func(ctx context.Context, w io.Writer, passphrase string) error
	Verify func(r io.Reader, passphrase string) error
}

// StackExporter is what the export asks of the deploy service of the system engine.
type StackExporter interface {
	// Check refuses an export that Prepare would refuse and changes nothing.
	Check(ctx context.Context, r StackExportRequest) error
	// Prepare dumps the databases and, unless the stack keeps running, stops it. After an error the stack is as it was.
	Prepare(ctx context.Context, r StackExportRequest) (StackExportParts, error)
	// Finish checks that the stack is as Prepare left it and removes the dumps.
	Finish(ctx context.Context, r StackExportRequest, commit string) error
	// Abort removes the dumps and, with start, starts the stack again.
	Abort(ctx context.Context, stack string, start bool) error
}

type noStackExport struct{}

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
	return r.Register(Definition{ID: ActionStackExport, WantsSecret: true, PreviewSecret: stackExportPreview, Plan: planStackExport})
}

func parseStackExport(args []string) (StackExportRequest, error) {
	if len(args) < 2 || len(args) > 3 || (len(args) == 3 && args[2] != StackExportKeepRunning) {
		return StackExportRequest{}, Argf("%s takes the stack, the file to write and at most %s", ActionStackExport, StackExportKeepRunning)
	}
	r := StackExportRequest{Stack: args[0], File: args[1], KeepRunning: len(args) == 3}
	if !restoreStack.MatchString(r.Stack) {
		return r, Argf("%s is not the name of a stack", r.Stack)
	}
	return r, checkStackArchiveFile(r.File)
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

func planStackExport(args []string, secret []byte) (Plan, error) {
	r, err := parseStackExport(args)
	if err != nil {
		return Plan{}, err
	}
	var in StackExportInput
	if json.Unmarshal(secret, &in) != nil || !stackPassphrase.MatchString(in.Passphrase) {
		return Plan{}, Argf(`the input is JSON {"passphrase": "...", "confirm": "..."} with a passphrase made by qhost: 8 groups of 4 lowercase letters and digits`)
	}
	if in.Confirm != backuptarget.ConfirmPart(in.Passphrase) {
		return Plan{}, Argf("the passphrase was not confirmed as saved, so nothing is exported: type its last group to confirm it")
	}
	how := stackExportStop
	if r.KeepRunning {
		how = StackExportKeepRunning
	}
	commands := func(uid string) []Command {
		return []Command{{Argv: []string{stepStackExport, uid, how, r.Stack, r.File}, Builtin: true, Secret: []byte(in.Passphrase), SecretLabel: stackExportPassphrase}}
	}
	return Plan{
		Sentence: stackExportSentence(r),
		Commands: commands(exportUIDPreview),
		Redact:   [][]byte{[]byte(in.Passphrase)},
		Resolve: func(ctx context.Context) ([]Command, error) {
			return commands(exportUIDMark + strconv.Itoa(ActingUID(ctx))), nil
		},
		NotReversible: "the archive stays where it is; delete it by hand when it is no longer needed, and start a stopped stack with 'sudo qhost stack start " + r.Stack + "'",
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if err := checkExportFile(r.File); err != nil {
				return nil, err
			}
			if err := stackExport.Check(ctx, r); err != nil {
				return nil, Refusef("%v", err)
			}
			return nil, nil
		},
	}, nil
}

func stackExportSentence(r StackExportRequest) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Export the stack %s into the new file %s, to move it to another host. ", r.Stack, r.File)
	if r.KeepRunning {
		b.WriteString("The stack keeps running: its databases are dumped, then its files are read while it may write, so the files in the archive need not fit together. " +
			"Without " + StackExportKeepRunning + " the stack stands still meanwhile. ")
	} else {
		b.WriteString("The deploy service first stops everything of the stack but its databases, dumps the databases and then stops them too, so that all data fits together. " +
			"The stack stays stopped afterwards, so that nothing is written that the archive lacks; 'sudo qhost stack start " + r.Stack + "' starts it again. " +
			"If a step fails, the stack starts again when it ran before. ")
	}
	b.WriteString("The archive holds the whole stack folder with secrets.env and the data folders, the settings of the stack, its named volumes, the dumps, and a list of its images, routes and ports. " +
		"It is encrypted with a passphrase that is shown only once: nobody can open the file without it, and qhost keeps it nowhere and cannot show it again. " +
		"The file gets the mode 0600 and the user that ran sudo as its owner, appears under its name only when it is complete and was read back, and never replaces a file or follows a link.")
	return b.String()
}

// runStackExportStep prepares the stack, writes the archive and reads it back. Whatever fails after the stop, the stack
// starts again when it ran before; that holds for an interrupt, too, which is why the signals are caught. The arguments
// are the owner (uid=<n>), stop or keep-running, the stack and the file.
func runStackExportStep(c Command) (err error) {
	bad := fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	if len(c.Argv) != 5 || !strings.HasPrefix(c.Argv[1], exportUIDMark) || !slices.Contains([]string{stackExportStop, StackExportKeepRunning}, c.Argv[2]) {
		return bad
	}
	uid, err := strconv.Atoi(strings.TrimPrefix(c.Argv[1], exportUIDMark))
	if err != nil || uid < 0 || !restoreStack.MatchString(c.Argv[3]) || checkStackArchiveFile(c.Argv[4]) != nil || len(c.Secret) == 0 {
		return bad
	}
	r := StackExportRequest{Stack: c.Argv[3], File: c.Argv[4], KeepRunning: c.Argv[2] == StackExportKeepRunning}
	signals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	ctx, cancel := context.WithTimeout(signals, stackDataTimeout)
	defer cancel()
	// The preparation ends on its own and then says how the stack was, which an interrupted call would not.
	parts, err := stackExport.Prepare(context.WithoutCancel(ctx), r)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = abortStackExport(r, parts.Running && !r.KeepRunning, err)
		}
	}()
	if err := checkStackParts(r.Stack, parts); err != nil {
		return err
	}
	passphrase := string(c.Secret)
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
func checkStackParts(stack string, p StackExportParts) error {
	for _, v := range p.Volumes {
		if !volumeName.MatchString(v.Name) || v.Mountpoint != volumeData(v.Name) {
			return fmt.Errorf("the volume %s does not lie in %s", v.Name, dockerVolumes)
		}
	}
	if p.Dumps != path.Join(DeployExportDir, stack) {
		return fmt.Errorf("the dumps do not lie in %s", DeployExportDir)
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

// abortStackExport puts the stack back after cause and says how it stands.
func abortStackExport(r StackExportRequest, start bool, cause error) error {
	if errors.Is(cause, context.Canceled) {
		cause = errors.New("the export was interrupted")
	}
	ctx, cancel := context.WithTimeout(context.Background(), stackCallTimeout)
	defer cancel()
	err := stackExport.Abort(ctx, r.Stack, start)
	switch {
	case err != nil && start:
		return fmt.Errorf("%w; the stack %s did not start again (%v): start it with 'sudo qhost stack start %s'", cause, r.Stack, err, r.Stack)
	case err != nil:
		return fmt.Errorf("%w; the dumps of the export could not be removed from %s: %v", cause, DeployExportDir, err)
	case start:
		return fmt.Errorf("%w; the stack %s was started again", cause, r.Stack)
	}
	return cause
}
