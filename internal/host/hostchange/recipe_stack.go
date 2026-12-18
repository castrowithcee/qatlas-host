package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// The Stack block of a recipe puts a container into the deployment. The root action writes the files of the stack
// into recipe.StackRoot, the local source qhost leads, and lets the deploy service of the system engine commit
// them: Git runs there only, because its .git must belong to root. The stack then rolls out by itself. Removing
// takes the stack down and removes its files with a commit. Data the stack keeps in its folder stays.
const (
	partStackHead   = "stack-head"
	partStackFolder = "stack-folder"
	partStackCommit = "stack-commit"
	partStackHalt   = "stack-halt"
	partStackFiles  = "stack-files"

	stepStackCommit = "stack-commit"
	stepStackStop   = "stack-stop"
	// stepStackStart starts a run of a stack whose files were just committed.
	stepStackStart = "stack-start"
	// stepStackRelease unbinds the source and removes its folder, but only where it holds nothing but its .git.
	stepStackRelease = "stack-release"

	// qhostProgram is how the actions call qhost itself, where it is installed.
	qhostProgram = "/usr/local/bin/qhost"

	stackStepTimeout = 11 * time.Minute

	secretsFile = "secrets.env"

	// OptionEnableDeploy is the argument of recipe.install that lets a container recipe set up the deploy service
	// first, when the host has none.
	OptionEnableDeploy = "--enable-deploy"
)

// StackService is what the Stack block asks of the deploy service of the system engine. Commit commits those of
// the files (paths below root) that are changes and none when there is nothing to commit; Changed lists those
// that still are changes. Stop stops the stack and is no error for a stack the service does not know.
type StackService interface {
	Bound(ctx context.Context, root string) (bool, error)
	Changed(ctx context.Context, root string, files []string) ([]string, error)
	Commit(ctx context.Context, root string, files []string) error
	Stop(ctx context.Context, stack string) error
	// Start starts a run of a stack whose files were just committed; a run the commit started already will do.
	Start(ctx context.Context, stack string) error
	// SetSecret writes a key of secrets.env of the stack, which Git never holds; Deploy starts a run of the stack.
	SetSecret(ctx context.Context, stack, key, value string) error
	// Release unbinds the source at root; no file is touched.
	Release(ctx context.Context, root string) error
	Deploy(ctx context.Context, stack string) error
	// JoinProxyNetwork sets the join of a service of the stack to its network with the proxy and returns where the
	// join is held (the State of control.StackNetworkResult). The join takes effect at the next rollout of the stack.
	JoinProxyNetwork(ctx context.Context, stack, service string) (string, error)
}

type noStackService struct{}

var errNoStackService = errors.New("the deploy service is not available to this program")

func (noStackService) Bound(context.Context, string) (bool, error) { return false, errNoStackService }
func (noStackService) Changed(context.Context, string, []string) ([]string, error) {
	return nil, errNoStackService
}
func (noStackService) Commit(context.Context, string, []string) error { return errNoStackService }
func (noStackService) Stop(context.Context, string) error             { return errNoStackService }
func (noStackService) Start(context.Context, string) error            { return errNoStackService }
func (noStackService) SetSecret(context.Context, string, string, string) error {
	return errNoStackService
}
func (noStackService) Deploy(context.Context, string) error { return errNoStackService }
func (noStackService) JoinProxyNetwork(context.Context, string, string) (string, error) {
	return "", errNoStackService
}
func (noStackService) Release(context.Context, string) error { return errNoStackService }

var stackService StackService = noStackService{}

// dockerInstalled says the host has a system Docker engine: its group exists, as the deploy service setup asks.
// Tests replace it.
var dockerInstalled = func() bool {
	_, err := hostadmin.NewHost(false).Group(hostadmin.GroupDocker)
	return err == nil
}

// SetStackService connects the Stack block to the deploy service; the command line does it at start.
func SetStackService(s StackService) { stackService = s }

// cutEnableDeploy removes OptionEnableDeploy from the arguments and says whether it was there.
func cutEnableDeploy(args []string) ([]string, bool) {
	rest := slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == OptionEnableDeploy })
	return rest, len(rest) != len(args)
}

// stackRun is what the parts of one Stack action learn at capture.
type stackRun struct {
	// created says the source folder was not there, so this change made it and may take it away again.
	created   bool
	needSetup bool
	needAdd   bool
	dirExists bool
	// keep are the entries of the stack folder, besides secrets.env, that may stay from an earlier install.
	keep []string
	// existing are the files of the stack that are on the host, for a removal.
	existing []string
}

// stackHeadState is the state of the part that opens the action. Its undo commits the files as they are then.
type stackHeadState struct {
	Recipe string   `json:"recipe"`
	Files  []string `json:"files,omitempty"`
	// Created says the change made the source folder. Committed says the files of the stack were committed, so
	// the deploy service knows the stack; both are known only for the parts that set them.
	Created   bool `json:"created,omitempty"`
	Committed bool `json:"committed,omitempty"`
	// Start says the undo also starts the stack after it commits the files; a reverse proxy that was removed must
	// serve again.
	Start bool `json:"start,omitempty"`
}

func stackCommand(step, name string, files []string) Command {
	return Command{Argv: append([]string{step, name}, files...), Builtin: true}
}

func runStackStep(c Command) error {
	if c.Argv[0] == stepStackRelease && len(c.Argv) == 1 {
		ctx, cancel := context.WithTimeout(context.Background(), stackStepTimeout)
		defer cancel()
		return runStackRelease(ctx)
	}
	bad := fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	if len(c.Argv) < 2 || !recipe.NamePattern.MatchString(c.Argv[1]) {
		return bad
	}
	for _, f := range c.Argv[2:] {
		if !recipe.ValidStackFile(f) {
			return bad
		}
	}
	files := stackPaths(c.Argv[1], c.Argv[2:])
	ctx, cancel := context.WithTimeout(context.Background(), stackStepTimeout)
	defer cancel()
	switch {
	case c.Argv[0] == stepStackSecrets && len(files) == 0:
		return setStackSecrets(ctx, c.Argv[1], c.Secret)
	case c.Argv[0] == stepStackStop && len(files) == 0:
		return stackService.Stop(ctx, c.Argv[1])
	case c.Argv[0] == stepStackStart && len(files) == 0:
		return stackService.Start(ctx, c.Argv[1])
	case c.Argv[0] == stepStackCommit && len(files) > 0:
		return stackService.Commit(ctx, recipe.StackRoot, files)
	}
	return bad
}

// stackOf renders the files of a container recipe: the names of the Stack step and the rendered files.
func stackOf(rec recipe.Recipe, backend string, values map[string]string) ([]recipe.RenderedFile, []string, error) {
	st, _ := rec.Stack()
	files, err := rec.Files(backend, values)
	if err != nil {
		return nil, nil, Argf("%v", err)
	}
	return files, stackNames(st), nil
}

func stackNames(st recipe.Stack) []string {
	names := make([]string, len(st.Files))
	for i, f := range st.Files {
		names[i] = f.Name
	}
	return names
}

func (a recipeActions) stackInstallParts(rec recipe.Recipe, values map[string]string, enable bool) ([]recipePart, error) {
	files, names, err := stackOf(rec, "", values)
	if err != nil {
		return nil, err
	}
	st, _ := rec.Stack()
	run := &stackRun{keep: st.Keep}
	folder, err := stackFolderPart(rec.Name, run)
	if err != nil {
		return nil, err
	}
	head := stackAddPart(rec.Name, names, run, enable)
	if st.Conflict != nil {
		capture := head.plan.Capture
		head.plan.Capture = func(ctx context.Context) (json.RawMessage, error) {
			if err := st.Conflict(); err != nil {
				return nil, Refusef("%v. qhost changed nothing", err)
			}
			return capture(ctx)
		}
	}
	parts := []recipePart{head, folder}
	for _, f := range files {
		p, err := stackFilePart(f)
		if err != nil {
			return nil, err
		}
		parts = append(parts, p)
	}
	halt := stackHaltPlan(rec.Name, names)
	commit := stackCommitPart(rec.Name, names)
	// A recipe that was removed comes back with the files of its last run, and such a commit alone starts no run.
	commit.plan.Sentence += " A run is started too, because a commit of files equal to those of the last run starts none."
	alone := commit.plan.Commands
	commit.plan.Commands = append(slices.Clone(alone), stackCommand(stepStackStart, rec.Name, nil))
	commit.plan.Resolve = func(ctx context.Context) ([]Command, error) {
		if len(givenSecrets(ctx, rec)) > 0 {
			return alone, nil // writing the secrets starts the run
		}
		return commit.plan.Commands, nil
	}
	if p, ok := proxyOf(rec.Name); ok {
		commit = proxyCommitPart(commit, p, names)
	}
	parts = append(parts, commit)
	if sp, ok := stackSecretsPart(rec); ok {
		parts = append(parts, sp)
	}
	return append(parts, recipePart{partStackHalt, halt}), nil
}

// stackHaltPlan has no command. Its undo stops the stack, but only if the files were committed: before that the
// deploy service skips the stack for its local changes and has nothing to stop. The seal reads that after the commands.
func stackHaltPlan(name string, files []string) Plan {
	return Plan{
		Capture: func(context.Context) (json.RawMessage, error) { return json.Marshal(stackHeadState{Recipe: name}) },
		Seal: func(ctx context.Context) (json.RawMessage, error) {
			left, err := stackService.Changed(ctx, recipe.StackRoot, stackPaths(name, files))
			return json.Marshal(stackHeadState{Recipe: name, Committed: err == nil && len(left) == 0})
		},
	}
}

// stackConfigureParts rewrites the files of the stack from the new settings and lets the deploy service commit
// them; the stack then rolls out again by itself. The first part only holds the undo, which commits the files as
// the undo puts them back.
func (a recipeActions) stackConfigureParts(rec recipe.Recipe, st recipe.Stack, values map[string]string) ([]recipePart, error) {
	files, err := fileParts(rec, st, pkgmgr.BackendName(a.env), values, false)
	if err != nil {
		return nil, err
	}
	_, names, err := stackOf(rec, "", values)
	if err != nil {
		return nil, err
	}
	head := Plan{Capture: func(context.Context) (json.RawMessage, error) {
		return json.Marshal(stackHeadState{Recipe: rec.Name, Files: names})
	}}
	parts := append([]recipePart{{partStackHead, head}}, files...)
	parts = append(parts, stackCommitPart(rec.Name, names))
	if sp, ok := stackSecretsPart(rec); ok {
		parts = append(parts, sp)
	}
	return parts, nil
}

func stackAddPart(name string, files []string, run *stackRun, enable bool) recipePart {
	setup := []Command{
		{Argv: []string{qhostProgram, "deploy-service", "setup", "--confirm", "--yes"}},
		{Argv: []string{qhostProgram, "area", "on", "deploy"}},
	}
	add := Command{Argv: []string{qhostProgram, "source", "add", recipe.StackRoot, "--yes"}}
	sentence := fmt.Sprintf("Make %s the local stack folder of the deployment, a Git repository without a remote that only qhost "+
		"writes to, with 'qhost source add'; the folder is created if it is missing, and nothing happens if it is bound already.", recipe.StackRoot)
	preview := []Command{add}
	if enable {
		sentence = "If the deploy service is not set up, set it up first with 'qhost deploy-service setup' and turn the area deploy on " +
			"with 'qhost area on deploy'; both stay if this change is undone. " + sentence
		preview = append(setup, add)
	}
	return recipePart{partStackHead, Plan{
		Sentence: sentence,
		Commands: preview,
		Resolve: func(context.Context) ([]Command, error) {
			var cmds []Command
			if run.needSetup {
				cmds = append(cmds, setup...)
			}
			if run.needAdd {
				cmds = append(cmds, add)
			}
			return cmds, nil
		},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if err := run.inspectRoot(ctx, name, enable); err != nil {
				return nil, err
			}
			if err := run.inspectDir(name); err != nil {
				return nil, err
			}
			return json.Marshal(stackHeadState{Recipe: name, Files: files, Created: run.created})
		},
		Check: func(ctx context.Context) error {
			if bound, err := stackService.Bound(ctx, recipe.StackRoot); err != nil || !bound {
				return fmt.Errorf("%s is not a source of the deploy service after the change: %v", recipe.StackRoot, err)
			}
			return nil
		},
	}}
}

// inspectRoot refuses what the Stack block needs and the host lacks: Docker, then the deploy service. It then reads
// the source folder: missing or empty it is created, one that holds only stack folders of a Git repository is
// qhost's own, and anything else belongs to someone and is not touched.
func (run *stackRun) inspectRoot(ctx context.Context, name string, enable bool) error {
	root := recipe.StackRoot
	if !dockerInstalled() {
		return Refusef("%s runs as a container and this host has no Docker engine. Install Docker first with the recipe docker: "+
			"sudo qhost software install docker. qhost changed nothing", name)
	}
	bound, err := stackService.Bound(ctx, root)
	if err != nil && !enable {
		return Refusef("%s needs the deploy service of qhost, which cannot be asked: %v. If it is not set up, install again with %s: "+
			"it sets up the deploy service and turns the area deploy on first. qhost changed nothing", name, err, OptionEnableDeploy)
	}
	run.needSetup = err != nil
	info, err := os.Lstat(root)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		run.needAdd, run.created = true, true
		return nil
	case err != nil:
		return fmt.Errorf("read %s: %w", root, err)
	case !info.IsDir():
		return Refusef("%s exists and is not a folder, and qhost keeps its stacks there; move it away or remove it, then try again", root)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return fmt.Errorf("read %s: %w", root, err)
	}
	if len(entries) > 0 && !holdsOnlyStacks(root, entries) {
		return Refusef("%s exists and holds something qhost did not put there, and qhost keeps its stacks there; "+
			"move that away, then try again. qhost changed nothing", root)
	}
	run.needAdd = !bound || run.needSetup
	return nil
}

func stackFolderPart(name string, run *stackRun) (recipePart, error) {
	dir := recipe.StackDir(name)
	plan, err := planCreateFolder(FileArgs(dir), nil)
	if err != nil {
		return recipePart{}, err
	}
	create, check := plan.Commands, plan.Check
	// The folder above does not exist yet when the capture runs: the source is made after it.
	plan.Capture = func(context.Context) (json.RawMessage, error) {
		if run.dirExists {
			return json.RawMessage(noFileState), nil
		}
		return json.Marshal(folderCreateState{Path: dir})
	}
	plan.Resolve = func(context.Context) ([]Command, error) {
		if run.dirExists {
			return nil, nil
		}
		return create, nil
	}
	plan.Check = func(ctx context.Context) error {
		if run.dirExists {
			return nil
		}
		return check(ctx)
	}
	return recipePart{partStackFolder, plan}, nil
}

// stackFilePart writes one new file. Its capture needs no read: the stack folder is new or empty, and may not
// exist yet.
func stackFilePart(f recipe.RenderedFile) (recipePart, error) {
	plan, err := planFileWrite(FileArgs(f.Path), f.Content)
	if err != nil {
		return recipePart{}, err
	}
	state := fileState{Path: f.Path}
	plan.Capture = func(context.Context) (json.RawMessage, error) { return json.Marshal(state) }
	plan.Seal = func(context.Context) (json.RawMessage, error) {
		after, err := resultOf(f.Path)
		if err != nil {
			return nil, err
		}
		state.After = &after
		return json.Marshal(state)
	}
	plan.Check = func(context.Context) error { return checkWritten(state, f.Content) }
	plan.Sentence = fmt.Sprintf("Write %s from the recipe.", f.Path)
	return recipePart{partFile, plan}, nil
}

func stackCommitPart(name string, files []string) recipePart {
	return recipePart{partStackCommit, Plan{
		Sentence: "Let the deploy service commit the files of the stack to the stack repository, because Git runs there and not here. " +
			"The stack then rolls out by itself.",
		Commands: []Command{stackCommand(stepStackCommit, name, files)},
		Check: func(ctx context.Context) error {
			left, err := stackService.Changed(ctx, recipe.StackRoot, stackPaths(name, files))
			if err != nil || len(left) > 0 {
				return fmt.Errorf("the deploy service did not commit the files of the stack %s: %v %v", name, left, err)
			}
			return nil
		},
	}}
}

func stackPaths(name string, files []string) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = name + "/" + f
	}
	return out
}

// inverseStack is the undo of the parts that only the Stack block has.
func inverseStack(ps recipePartState) (Plan, error) {
	switch ps.Kind {
	case partStackFolder:
		if string(ps.State) == noFileState {
			return Plan{}, nil
		}
		return inverseCreateFolder(ps.State)
	case partStackCommit, partStackSecrets:
		return Plan{}, nil
	case partStackFiles:
		return inverseStackFiles(ps.State)
	}
	var st stackHeadState
	if err := decodeState(ps.State, &st); err != nil {
		return Plan{}, err
	}
	if !recipe.NamePattern.MatchString(st.Recipe) {
		return Plan{}, errors.New("the recorded state of the stack is not usable")
	}
	if ps.Kind == partStackHalt {
		if !st.Committed {
			return Plan{}, nil
		}
		return Plan{Sentence: "Stop the stack " + st.Recipe + " through the deploy service, if it runs.",
			Commands: []Command{stackCommand(stepStackStop, st.Recipe, nil)}}, nil
	}
	plan := Plan{}
	if len(st.Files) > 0 {
		plan.Sentence = "Let the deploy service commit the files of the stack " + st.Recipe + " as they are now, so that the " +
			"repository matches the folder again. A stack that is put back stays stopped until 'qhost stack start'."
		plan.Commands = []Command{stackCommand(stepStackCommit, st.Recipe, st.Files)}
		if p, ok := proxyOf(st.Recipe); ok {
			plan.Sentence += " Where the proxy is back, the files of the routes are written from the list of routes as it is now." + p.differing()
			plan.Commands = []Command{proxyRoutesCommand(verbProxy, p, st.Files)}
		}
	}
	if st.Start {
		plan.Sentence += " Start the stack " + st.Recipe + " with a run of the deploy service."
		plan.Commands = append(plan.Commands, stackCommand(stepStackStart, st.Recipe, nil))
	}
	if st.Created {
		plan.Sentence += " Release the source " + recipe.StackRoot + " and remove its folder if nothing but its .git is in it, because this change made it."
		plan.Commands = append(plan.Commands, Command{Argv: []string{stepStackRelease}, Builtin: true})
	}
	return plan, nil
}

// runStackRelease unbinds the source and removes its folder, unless something but .git is in it.
func runStackRelease(ctx context.Context) error {
	root := recipe.StackRoot
	if info, err := os.Lstat(root); errors.Is(err, fs.ErrNotExist) || (err == nil && !info.IsDir()) {
		return nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	if len(entries) != 1 || entries[0].Name() != ".git" || !entries[0].IsDir() {
		return nil
	}
	if err := stackService.Release(ctx, root); err != nil {
		return err
	}
	// The file steps never write in a .git folder, so the folder this change made is taken away here: only .git
	// is in it, and a link is removed as a link, never followed.
	if err := os.RemoveAll(filepath.Join(root, ".git")); err != nil {
		return err
	}
	return os.Remove(root)
}
