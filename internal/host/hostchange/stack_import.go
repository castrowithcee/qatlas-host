package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"strings"
)

const (
	// ActionStackImport makes a stack of an archive of stack.export a source of its own on this host:
	// <file> <folder> <sha256 of the file> [enable-deploy]. Its secret input is StackImportInput. It runs what a file
	// from elsewhere says, so it cannot be proposed.
	ActionStackImport = "stack.import"

	// StackImportEnableDeploy is the argument that lets the import set up the deploy service first when it is missing.
	StackImportEnableDeploy = "enable-deploy"

	// StackImportStage is the private folder the archive is unpacked into.
	StackImportStage = "/var/lib/qhost-host/import"

	stepStackImport       = "stack-import"
	stackImportPassphrase = "<passphrase>"
)

var (
	stackImportSum     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	stackImportPreview = []byte(`{"passphrase":"preview-only-passphrase"}`)
)

// StackImportInput is the secret input of stack.import.
type StackImportInput struct {
	Passphrase string `json:"passphrase"`
}

// StackImportRequest is one import: the archive, the folder that becomes the source with the stack at its root, and the
// checksum of the archive the person saw the preview of.
type StackImportRequest struct{ File, Folder, SHA256 string }

// StackImportParts is what the archive holds for the import.
type StackImportParts struct {
	Stack string
	// Volumes are the named volumes that have data in the archive, in volumes/<key>.
	Volumes []StackImportVolume
	// Dumps are the dumps that are loaded, in dumps/<file>.
	Dumps []StackDump
	// Versioned are the files of the stack folder Git tracked on the old host.
	Versioned []string
	// Images are the images the import may pull.
	Images []string
}

// StackImportVolume is a named volume: its key in the compose files and its Docker name.
type StackImportVolume struct{ Key, Name string }

// StackImportAccess is what the access of the deploy service to the folder changed on the host.
type StackImportAccess struct {
	DropIn bool
	Label  bool
}

// StackImporter is what an import needs besides the root steps: the reading of the archive and the deploy service of
// the system engine.
type StackImporter interface {
	// Ready tells why the deploy service cannot be asked, nil when it answers.
	Ready(ctx context.Context) error
	// Check reads the archive and refuses an import that Unpack would refuse; it changes nothing. Without service it
	// leaves out what only the deploy service knows.
	Check(ctx context.Context, r StackImportRequest, passphrase string, service bool) error
	// Unpack unpacks the archive into the empty folder dir while it checks it, as Check does with the deploy service. An
	// error means that nothing in dir may be used.
	Unpack(ctx context.Context, r StackImportRequest, passphrase, dir string) (StackImportParts, error)
	// Access lets the deploy service use the folder. What it changed is in the answer, also after an error.
	Access(ctx context.Context, folder string) (StackImportAccess, error)
	// Bind makes the folder a source with the stack stopped.
	Bind(ctx context.Context, folder string, p StackImportParts) error
	// Load pulls the images and loads the dumps; Start starts the first run and waits until it succeeded. note is what
	// the person should know about a run that did.
	Load(ctx context.Context, p StackImportParts) error
	Start(ctx context.Context, stack string) (note string, err error)
	// Remove takes back all that the deploy service has of the stack and of the source, whatever was reached. clear
	// empties the folder but for its repository, for what the service could not delete.
	Remove(ctx context.Context, folder, stack string, clear func() error) error
	// Revoke takes back what Access changed.
	Revoke(ctx context.Context, folder string, a StackImportAccess) error
}

type noStackImport struct{}

func (noStackImport) Ready(context.Context) error { return errNoStackService }
func (noStackImport) Check(context.Context, StackImportRequest, string, bool) error {
	return errNoStackService
}
func (noStackImport) Unpack(context.Context, StackImportRequest, string, string) (StackImportParts, error) {
	return StackImportParts{}, errNoStackService
}
func (noStackImport) Access(context.Context, string) (StackImportAccess, error) {
	return StackImportAccess{}, errNoStackService
}
func (noStackImport) Bind(context.Context, string, StackImportParts) error { return errNoStackService }
func (noStackImport) Load(context.Context, StackImportParts) error         { return errNoStackService }
func (noStackImport) Start(context.Context, string) (string, error) {
	return "", errNoStackService
}
func (noStackImport) Remove(context.Context, string, string, func() error) error {
	return errNoStackService
}
func (noStackImport) Revoke(context.Context, string, StackImportAccess) error {
	return errNoStackService
}

var stackImport StackImporter = noStackImport{}

// SetStackImport connects the import of a stack to the archive and the deploy service; the command line does it at start.
func SetStackImport(s StackImporter) { stackImport = s }

func registerStackImportAction(r *Registry) error {
	return r.Register(Definition{ID: ActionStackImport, WantsSecret: true, PreviewSecret: stackImportPreview, Plan: planStackImport})
}

func parseStackImport(args []string) (r StackImportRequest, enable bool, err error) {
	if len(args) < 3 || len(args) > 4 || (len(args) == 4 && args[3] != StackImportEnableDeploy) {
		return r, false, Argf("%s takes the archive, the folder of the new source, the SHA-256 checksum of the archive and at most %s", ActionStackImport, StackImportEnableDeploy)
	}
	r = StackImportRequest{File: args[0], Folder: args[1], SHA256: args[2]}
	if !stackImportSum.MatchString(r.SHA256) {
		return r, false, Argf("%s is not a SHA-256 checksum; 'qhost stack import --plan' shows the one of the archive", r.SHA256)
	}
	if err := checkCleanPath(r.File); err != nil {
		return r, false, err
	}
	if err := checkStackFolder(r.Folder); err != nil {
		return r, false, Refusef("%s cannot become the folder of a source: %v", r.Folder, err)
	}
	return r, len(args) == 4, nil
}

func planStackImport(args []string, secret []byte) (Plan, error) {
	r, enable, err := parseStackImport(args)
	if err != nil {
		return Plan{}, err
	}
	var in StackImportInput
	if json.Unmarshal(secret, &in) != nil || in.Passphrase == "" {
		return Plan{}, Argf(`the input is JSON {"passphrase": "..."} with the passphrase of the archive`)
	}
	setup := []Command{
		{Argv: []string{qhostProgram, "deploy-service", "setup", "--confirm", "--yes"}},
		{Argv: []string{qhostProgram, "area", "on", "deploy"}},
	}
	step := Command{Argv: []string{stepStackImport, r.File, r.Folder, r.SHA256}, Builtin: true, Secret: []byte(in.Passphrase), SecretLabel: stackImportPassphrase}
	preview := []Command{step}
	if enable {
		preview = append(setup, step)
	}
	needSetup := false
	return Plan{
		Sentence:  stackImportSentence(r, enable),
		Commands:  preview,
		Live:      true,
		TakesBack: true,
		Redact:    [][]byte{[]byte(in.Passphrase)},
		NotReversible: "the stack may have new data since; remove it for good with 'sudo qhost stack remove <stack>', then unbind its folder with " +
			"'sudo qhost source remove " + r.Folder + "'",
		Resolve: func(context.Context) ([]Command, error) {
			if needSetup {
				return preview, nil
			}
			return []Command{step}, nil
		},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if !dockerInstalled() {
				return nil, Refusef("a stack runs in containers and this host has no Docker engine. Install Docker first with the recipe docker: " +
					"sudo qhost software install docker. qhost changed nothing")
			}
			ready := stackImport.Ready(ctx)
			if ready != nil && !enable {
				return nil, Refusef("the import needs the deploy service of qhost, which cannot be asked: %v. If it is not set up, import again with --enable-deploy: "+
					"that sets up the deploy service and turns the area deploy on first. qhost changed nothing", ready)
			}
			needSetup = ready != nil
			if err := checkNewFolder(r.Folder); err != nil {
				return nil, err
			}
			if err := stackImport.Check(ctx, r, in.Passphrase, !needSetup); err != nil {
				return nil, Refusef("%v", err)
			}
			return nil, nil
		},
	}, nil
}

// checkNewFolder refuses a folder that is there already or whose parents lead through a link.
func checkNewFolder(dir string) error {
	if _, err := os.Lstat(dir); err == nil {
		return Refusef("%s exists already; the import makes the folder itself, so name one that does not exist", dir)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return checkRestoreParents([]restoreItem{{Dest: dir}})
}

func stackImportSentence(r StackImportRequest, enable bool) string {
	var b strings.Builder
	if enable {
		b.WriteString("If the deploy service is not set up, set it up first with 'qhost deploy-service setup' and turn the area deploy on " +
			"with 'qhost area on deploy'; both stay, also when the import is taken back. ")
	}
	b.WriteString("Import the stack of the archive " + r.File + " into the new folder " + r.Folder + ", which becomes a local source without a remote with the stack at its root. " +
		"qhost opens the archive with its passphrase, unpacks it into a private folder and checks that it is the file you saw the preview of. " +
		"Then it copies the files with their owners as numbers and modes, sets secrets.env and the settings of the stack, creates the named volumes and fills them, " +
		"commits the files that define the stack, pulls the images, loads the dumps into the databases, starts the stack and waits for its first run. " +
		"The stack may then do on this host whatever its compose files say, as the preview lists it. " +
		"Routes and ports of the old host are not set up. " +
		"If a step fails or you interrupt it, qhost takes everything back that the import made, with the images it pulled. The archive and the old host stay as they are.")
	return b.String()
}
