package hostchange

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
)

const (
	// ActionStackImport makes a stack of an archive of stack.export a source of its own on this host, or a folder of a
	// source that exists: <file> <folder> <sha256 of the file> [enable-deploy | into=<source>]
	// [engine=rootless:<user>] [handover]; the last says the archive is that of a handover (stack_handover.go). Its secret input is StackImportInput. It runs what a file from elsewhere says, so it cannot
	// be proposed.
	ActionStackImport = "stack.import"

	// StackImportEnableDeploy is the argument that lets the import set up the deploy service first when it is missing.
	StackImportEnableDeploy = "enable-deploy"

	// StackImportInto begins the argument that names the folder of the source the stack goes into; <folder> is then the
	// folder named like the stack in it.
	StackImportInto = "into="

	// StackImportEngine begins the argument that names the rootless engine the stack goes into; without it, it goes into the
	// system engine. The deploy service of a rootless engine must be there, so enable-deploy does not go with it.
	StackImportEngine = "engine="

	// StackImportStage is the private folder the archive is unpacked into.
	StackImportStage = "/var/lib/qhost-host/import"

	stepStackImport       = "stack-import"
	stackImportPassphrase = "<passphrase>"
)

var (
	stackImportSum     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	stackImportPreview = []byte(`{"passphrase":"preview-only-passphrase","identity":"AGE-SECRET-KEY-1` + strings.Repeat("Q", 58) + `"}`)
)

// StackImportInput is the secret input of stack.import: the passphrase, or for the archive of a handover the private key
// that opens it, in the text form of age.
type StackImportInput struct {
	Passphrase string `json:"passphrase,omitempty"`
	Identity   string `json:"identity,omitempty"`
}

// StackImportRequest is one import: the archive, the folder of the stack, and the checksum of the archive the person saw
// the preview of. The folder becomes a source with the stack at its root, or lies in the source Into when that is set.
// Engine is the rootless engine it goes into, empty for the system engine. Handover says the archive is that of a handover;
// its private key then takes the place of the passphrase everywhere.
type StackImportRequest struct {
	File, Folder, SHA256, Into, Engine string
	Handover                           bool
}

// Source is the folder of the source that has the stack after the import.
func (r StackImportRequest) Source() string { return cmp.Or(r.Into, r.Folder) }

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
	// Setup looks at the host as it is then and tells what the import does with each route and port of the old host.
	Setup func(context.Context) []StackImportSetup
}

// StackImportVolume is a named volume: its key in the compose files and its Docker name.
type StackImportVolume struct{ Key, Name string }

// StackImportAccess is what the access of the deploy service to the folder changed on the host.
type StackImportAccess struct {
	DropIn bool
	Label  bool
}

// StackImporter is what an import needs besides the root steps: the reading of the archive and the deploy service of
// its engine.
type StackImporter interface {
	// Engine returns ctx for the other calls about a stack of the engine and, for a rootless one, what root has to know of
	// it: its IDs are those the system gives its user, not only the word of its deploy service.
	Engine(ctx context.Context, engine string) (context.Context, *RootlessEngine, error)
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
	// Label gives dir, a folder in the source, the SELinux labels of the source.
	Label(ctx context.Context, source, dir string) error
	// Commit lets the deploy service take the stack from StackImportPlace into the source, stopped and in one commit. It
	// does not end early with ctx, so that its answer says what became of the stack.
	Commit(ctx context.Context, r StackImportRequest, p StackImportParts) (commit string, err error)
	// Load pulls the images and loads the dumps; Start starts the first run and waits until it succeeded. note is what
	// the person should know about a run that did.
	Load(ctx context.Context, p StackImportParts) error
	Start(ctx context.Context, stack string) (note string, err error)
	// Remove takes back all that the deploy service has of the stack, and of a source of its own, whatever was reached. In
	// a source that exists it reverts the commit and returns the revert. clear empties the folder but for its repository,
	// for what the service could not delete.
	Remove(ctx context.Context, r StackImportRequest, stack string, clear func() error) (revert string, err error)
	// Revoke takes back what Access changed.
	Revoke(ctx context.Context, folder string, a StackImportAccess) error
}

type noStackImport struct{}

func (noStackImport) Engine(ctx context.Context, _ string) (context.Context, *RootlessEngine, error) {
	return ctx, nil, errNoStackService
}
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
func (noStackImport) Label(context.Context, string, string) error { return errNoStackService }
func (noStackImport) Commit(context.Context, StackImportRequest, StackImportParts) (string, error) {
	return "", errNoStackService
}
func (noStackImport) Remove(context.Context, StackImportRequest, string, func() error) (string, error) {
	return "", errNoStackService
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
	bad := Argf("%s takes the archive, the folder of the stack, the SHA-256 checksum of the archive, at most one of %s and %s<source>, and %s%s<user>, which does not go with %s",
		ActionStackImport, StackImportEnableDeploy, StackImportInto, StackImportEngine, RootlessPrefix, StackImportEnableDeploy)
	if len(args) < 3 {
		return r, false, bad
	}
	r = StackImportRequest{File: args[0], Folder: args[1], SHA256: args[2]}
	if enable, err = r.extras(args[3:]); err != nil {
		return r, false, err
	}
	if enable && (r.Into+r.Engine != "" || r.Handover) {
		return r, false, bad
	}
	if !stackImportSum.MatchString(r.SHA256) {
		return r, false, Argf("%s is not a SHA-256 checksum; 'qhost stack import --plan' shows the one of the archive", r.SHA256)
	}
	check := checkCleanPath
	if r.Handover {
		check = checkHandoverFile
	}
	if err := check(r.File); err != nil {
		return r, false, err
	}
	if err := checkStackFolder(r.Folder); err != nil {
		return r, false, Refusef("%s cannot become the folder of a source: %v", r.Folder, err)
	}
	if r.Into != "" {
		if err := checkCleanPath(r.Into); err != nil {
			return r, false, err
		}
		if path.Dir(r.Folder) != r.Into {
			return r, false, Argf("%s does not lie directly in the source %s", r.Folder, r.Into)
		}
	}
	return r, enable, nil
}

// extras reads the arguments behind the checksum, each at most once.
func (r *StackImportRequest) extras(args []string) (enable bool, err error) {
	for _, x := range args {
		into, isInto := strings.CutPrefix(x, StackImportInto)
		engine, isEngine := strings.CutPrefix(x, StackImportEngine)
		switch {
		case isInto && into != "" && r.Into == "":
			r.Into = into
		case isEngine && r.Engine == "":
			if err := checkRootlessID(engine); err != nil {
				return false, err
			}
			r.Engine = engine
		case x == StackImportEnableDeploy && !enable:
			enable = true
		case x == StackImportHandover && !r.Handover:
			r.Handover = true
		default:
			return false, Argf("%s does not take %q here", ActionStackImport, x)
		}
	}
	return enable, nil
}

func planStackImport(args []string, secret []byte) (Plan, error) {
	r, enable, err := parseStackImport(args)
	if err != nil {
		return Plan{}, err
	}
	opens, label, err := r.secret(secret)
	if err != nil {
		return Plan{}, err
	}
	setup := []Command{
		{Argv: []string{qhostProgram, "deploy-service", "setup", "--confirm", "--yes"}},
		{Argv: []string{qhostProgram, "area", "on", "deploy"}},
	}
	argv := []string{stepStackImport, r.File, r.Folder, r.SHA256}
	if r.Into != "" {
		argv = append(argv, StackImportInto+r.Into)
	}
	if r.Engine != "" {
		argv = append(argv, StackImportEngine+r.Engine)
	}
	if r.Handover {
		argv = append(argv, StackImportHandover)
	}
	step := Command{Argv: argv, Builtin: true, Secret: []byte(opens), SecretLabel: label}
	preview := []Command{step}
	if enable {
		preview = append(setup, step)
	}
	needSetup := false
	return Plan{
		Sentence:  r.forHandover(stackImportSentence(r, enable)),
		Commands:  preview,
		Live:      true,
		TakesBack: true,
		Redact:    [][]byte{[]byte(opens)},

		NotReversible: stackImportUndone(r),
		Resolve: func(context.Context) ([]Command, error) {
			if needSetup {
				return preview, nil
			}
			return []Command{step}, nil
		},
		Capture: func(ctx context.Context) (_ json.RawMessage, err error) {
			needSetup, err = captureStackImport(ctx, r, enable, opens)
			return nil, err
		},
	}, nil
}

// secret reads what opens the archive from the input of the action, with the label that stands for it.
func (r StackImportRequest) secret(input []byte) (opens, label string, err error) {
	var in StackImportInput
	err = json.Unmarshal(input, &in)
	switch {
	case r.Handover && (err != nil || !stackIdentity.MatchString(in.Identity)):
		return "", "", Argf(`the input is JSON {"identity": "..."} with the private key of the handover`)
	case r.Handover:
		return in.Identity, stackImportKey, nil
	case err != nil || in.Passphrase == "":
		return "", "", Argf(`the input is JSON {"passphrase": "..."} with the passphrase of the archive`)
	}
	return in.Passphrase, stackImportPassphrase, nil
}

func stackImportUndone(r StackImportRequest) string {
	const data = "the stack may have new data since; "
	if r.Engine != "" {
		return data + "take it down with its volumes as the user of the engine with 'docker compose down -v', then unbind its source with 'sudo qhost source remove " + r.Source() +
			"', or delete the folder in a source that other stacks use and commit that"
	}
	undone := data + "remove it for good with 'sudo qhost stack remove <stack>', which also removes its routes and asks for each of its ports"
	if r.Into != "" {
		return undone + ", and commits its removal from the source"
	}
	return undone + ", then unbind its folder with 'sudo qhost source remove " + r.Folder + "'"
}

// captureStackImport refuses an import that would fail, before anything is made, and tells whether the deploy service has
// to be set up first.
func captureStackImport(ctx context.Context, r StackImportRequest, enable bool, passphrase string) (needSetup bool, err error) {
	if r.Handover {
		if err := needsHandover(ctx); err != nil {
			return false, err
		}
	}
	if r.Engine != "" {
		return false, captureRootlessImport(ctx, r, passphrase)
	}
	if !dockerInstalled() {
		return false, Refusef("a stack runs in containers and this host has no Docker engine. Install Docker first with the recipe docker: " +
			"sudo qhost software install docker. qhost changed nothing")
	}
	ready := stackImport.Ready(ctx)
	switch {
	case ready != nil && r.Into != "":
		return false, Refusef("the import needs the deploy service of qhost, which has the source and cannot be asked: %v. qhost changed nothing", ready)
	case ready != nil && !enable:
		return false, Refusef("the import needs the deploy service of qhost, which cannot be asked: %v. If it is not set up, import again with --enable-deploy: "+
			"that sets up the deploy service and turns the area deploy on first. qhost changed nothing", ready)
	}
	needSetup = ready != nil
	if err := checkNewFolder(r.Folder); err != nil {
		return false, err
	}
	if err := stackImport.Check(ctx, r, passphrase, !needSetup); err != nil {
		return false, Refusef("%v", err)
	}
	return needSetup, nil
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

const stackImportRights = "The stack may then do on this host whatever its compose files say, as the preview lists it. " +
	"A service that gets a route joins the network with the proxy before the first run. Once that run succeeded, qhost adds the routes and opens the ports of the old host as the preview lists them, each as a change of its own (" +
	ActionRouteAdd + ", " + ActionFirewallOpen + "); one that fails is taken back alone and the import stands. "

func stackImportSentence(r StackImportRequest, enable bool) string {
	if r.Engine != "" {
		return rootlessImportSentence(r)
	}
	var b strings.Builder
	if enable {
		b.WriteString("If the deploy service is not set up, set it up first with 'qhost deploy-service setup' and turn the area deploy on " +
			"with 'qhost area on deploy'; both stay, also when the import is taken back. ")
	}
	if r.Into != "" {
		return "Import the stack of the archive " + r.File + " into the source " + r.Into + " as its new folder " + r.Folder + ". " +
			"qhost opens the archive with its passphrase, unpacks it into a private folder and checks that it is the file you saw the preview of. " +
			"Then it creates the named volumes and fills them, copies the files of the stack into the source with their owners as numbers and modes, " +
			"commits the files that define the stack together with its settings file, pushes the commit when the source has a remote, " +
			"pulls the images, loads the dumps into the databases, starts the stack and waits for its first run. " + stackImportRights +
			"If a step before that fails or you interrupt it, qhost takes everything back that the import made, with the images it pulled, and reverts its commit with another one. " +
			"The source, its other stacks, the archive and the old host stay as they are."
	}
	b.WriteString("Import the stack of the archive " + r.File + " into the new folder " + r.Folder + ", which becomes a local source without a remote with the stack at its root. " +
		"qhost opens the archive with its passphrase, unpacks it into a private folder and checks that it is the file you saw the preview of. " +
		"Then it copies the files with their owners as numbers and modes, sets secrets.env and the settings of the stack, creates the named volumes and fills them, " +
		"commits the files that define the stack, pulls the images, loads the dumps into the databases, starts the stack and waits for its first run. " + stackImportRights +
		"If a step before that fails or you interrupt it, qhost takes everything back that the import made, with the images it pulled. The archive and the old host stay as they are.")
	return b.String()
}
