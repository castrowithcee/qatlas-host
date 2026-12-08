package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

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

	// qhostProgram is how the actions call qhost itself, where it is installed.
	qhostProgram = "/usr/local/bin/qhost"

	stackStepTimeout = 11 * time.Minute
)

// StackService is what the Stack block asks of the deploy service of the system engine. Commit commits those of
// the files (paths below root) that are changes and none when there is nothing to commit; Changed lists those
// that still are changes. Stop stops the stack and is no error for a stack the service does not know.
type StackService interface {
	Bound(ctx context.Context, root string) (bool, error)
	Changed(ctx context.Context, root string, files []string) ([]string, error)
	Commit(ctx context.Context, root string, files []string) error
	Stop(ctx context.Context, stack string) error
}

type noStackService struct{}

var errNoStackService = errors.New("the deploy service is not available to this program")

func (noStackService) Bound(context.Context, string) (bool, error) { return false, errNoStackService }
func (noStackService) Changed(context.Context, string, []string) ([]string, error) {
	return nil, errNoStackService
}
func (noStackService) Commit(context.Context, string, []string) error { return errNoStackService }
func (noStackService) Stop(context.Context, string) error             { return errNoStackService }

var stackService StackService = noStackService{}

// SetStackService connects the Stack block to the deploy service; the command line does it at start.
func SetStackService(s StackService) { stackService = s }

// stackRun is what the parts of one Stack action learn at capture.
type stackRun struct {
	needAdd   bool
	dirExists bool
	// existing are the files of the stack that are on the host, for a removal.
	existing []string
}

// stackHeadState is the state of the part that opens the action. Its undo commits the files as they are then.
type stackHeadState struct {
	Recipe string   `json:"recipe"`
	Files  []string `json:"files,omitempty"`
}

func stackCommand(step, name string, files []string) Command {
	return Command{Argv: append([]string{step, name}, files...), Builtin: true}
}

func runStackStep(c Command) error {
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
	case c.Argv[0] == stepStackStop && len(files) == 0:
		return stackService.Stop(ctx, c.Argv[1])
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
	names := make([]string, len(st.Files))
	for i, f := range st.Files {
		names[i] = f.Name
	}
	return files, names, nil
}

func (a recipeActions) stackInstallParts(rec recipe.Recipe, values map[string]string) ([]recipePart, error) {
	files, names, err := stackOf(rec, "", values)
	if err != nil {
		return nil, err
	}
	run := &stackRun{}
	folder, err := stackFolderPart(rec.Name, run)
	if err != nil {
		return nil, err
	}
	parts := []recipePart{stackAddPart(rec.Name, names, run), folder}
	for _, f := range files {
		p, err := stackFilePart(f)
		if err != nil {
			return nil, err
		}
		parts = append(parts, p)
	}
	halt := Plan{Capture: func(context.Context) (json.RawMessage, error) { return json.Marshal(stackHeadState{Recipe: rec.Name}) }}
	return append(parts, stackCommitPart(rec.Name, names), recipePart{partStackHalt, halt}), nil
}

func stackAddPart(name string, files []string, run *stackRun) recipePart {
	add := []Command{{Argv: []string{qhostProgram, "source", "add", recipe.StackRoot, "--yes"}}}
	return recipePart{partStackHead, Plan{
		Sentence: fmt.Sprintf("Make %s the local stack folder of the deployment, a Git repository without a remote that only qhost "+
			"writes to, with 'qhost source add'; the folder is created if it is missing, and nothing happens if it is bound already.", recipe.StackRoot),
		Commands: add,
		Resolve: func(context.Context) ([]Command, error) {
			if run.needAdd {
				return add, nil
			}
			return nil, nil
		},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if err := run.inspectRoot(ctx); err != nil {
				return nil, err
			}
			if err := run.inspectDir(name); err != nil {
				return nil, err
			}
			return json.Marshal(stackHeadState{Recipe: name, Files: files})
		},
		Check: func(ctx context.Context) error {
			if bound, err := stackService.Bound(ctx, recipe.StackRoot); err != nil || !bound {
				return fmt.Errorf("%s is not a source of the deploy service after the change: %v", recipe.StackRoot, err)
			}
			return nil
		},
	}}
}

// inspectRoot reads the source folder: missing or empty it is created, one that holds only stack folders of a
// Git repository is qhost's own, and anything else belongs to someone and is not touched.
func (run *stackRun) inspectRoot(ctx context.Context) error {
	root := recipe.StackRoot
	info, err := os.Lstat(root)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		run.needAdd = true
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
	bound, err := stackService.Bound(ctx, root)
	if err != nil {
		return Refusef("the deploy service cannot be asked about %s: %v", root, err)
	}
	run.needAdd = !bound
	return nil
}

// holdsOnlyStacks says the folder is a Git repository with nothing but folders in it, which is how qhost leaves it.
func holdsOnlyStacks(root string, entries []fs.DirEntry) bool {
	git := false
	for _, e := range entries {
		if !e.IsDir() {
			return false
		}
		if e.Name() == ".git" {
			git = true
		} else if !recipe.NamePattern.MatchString(e.Name()) {
			return false
		}
	}
	info, err := os.Lstat(filepath.Join(root, ".git"))
	return git && err == nil && info.IsDir()
}

// inspectDir refuses a stack folder that holds anything; an empty one is used.
func (run *stackRun) inspectDir(name string) error {
	dir := recipe.StackDir(name)
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", dir, err)
	}
	if !info.IsDir() {
		return Refusef("%s exists and is not a folder; move it away, then try again", dir)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) > 0 {
		return Refusef("%s exists and is not empty, so it belongs to a stack qhost does not lead; "+
			"move it away or remove it, then try again", dir)
	}
	run.dirExists = true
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
	case partStackCommit:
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
		return Plan{Sentence: "Stop the stack " + st.Recipe + " through the deploy service, if it runs.",
			Commands: []Command{stackCommand(stepStackStop, st.Recipe, nil)}}, nil
	}
	if len(st.Files) == 0 {
		return Plan{}, nil
	}
	return Plan{Sentence: "Let the deploy service commit the files of the stack " + st.Recipe + " as they are now, so that the " +
		"repository matches the folder again. A stack that is put back stays stopped until 'qhost stack start'.",
		Commands: []Command{stackCommand(stepStackCommit, st.Recipe, st.Files)}}, nil
}
