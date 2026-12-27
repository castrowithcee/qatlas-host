package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// The undo of a Stack action commits the files as it puts them back. A file whose change by hand was not committed is
// the exception: nobody released that change, so the undo commits what was committed before and leaves the change in the
// folder as it was. No run may take the change meanwhile, although a run reads the files of the folder while it works
// and starts only from a folder without changes. So before the first file goes back, stepStackHold adds a file that
// blocks the stack like any change that is not committed and waits for a run that is under way. stepStackRestore takes
// it away once the commit stands and the change itself blocks the stack. An undo that ends in between leaves it there.
const (
	stepStackHold    = "stack-hold"
	stepStackRestore = "stack-restore"

	stackHoldFile = "qhost-undo-unfinished.txt"
	stackHoldText = "qhost is taking a change of this stack back. If this file stays, that did not finish.\n" +
		"While it lies here and is not committed, the deploy service starts no run of this stack.\n" +
		"See the other changes with 'qhost source changes' and commit or discard them; then discard this file as well.\n"
)

// stackUndoService is what the undo of a Stack action asks of the deploy service besides Commit.
type stackUndoService interface {
	// Committed returns the commit the source is at and those of the files (paths below root) with a change since.
	Committed(ctx context.Context, root string, files []string) (commit string, open []string, err error)
	// Idle waits until no work on the stack is under way; guard is a file below root that is not committed and keeps new
	// runs from starting.
	Idle(ctx context.Context, root, stack, guard string) error
	// Restore commits the files as commit has them and does not touch the folder.
	Restore(ctx context.Context, root, commit string, files []string) error
}

func (noStackService) Committed(context.Context, string, []string) (string, []string, error) {
	return "", nil, errNoStackService
}
func (noStackService) Idle(context.Context, string, string, string) error { return errNoStackService }
func (noStackService) Restore(context.Context, string, string, []string) error {
	return errNoStackService
}

// stackHeadState is the state of the part that opens the action. Its undo commits the files as they are then, but those
// of Uncommitted as they are in Commit.
type stackHeadState struct {
	Recipe string   `json:"recipe"`
	Files  []string `json:"files,omitempty"`
	// Commit is the commit the source was at before the change, and Uncommitted are those of Files with a change that was
	// not committed then. Commit is empty in an entry of a release that did not record it and for a source that was not
	// bound yet.
	Commit      string   `json:"commit,omitempty"`
	Uncommitted []string `json:"uncommitted,omitempty"`
	// RoutesStay says the change does not touch the files of the routes of a reverse proxy, so its undo does not either.
	RoutesStay bool `json:"routes_stay,omitempty"`
	// Created says the change made the source folder. Committed says the files of the stack were committed, so
	// the deploy service knows the stack; both are known only for the parts that set them.
	Created   bool `json:"created,omitempty"`
	Committed bool `json:"committed,omitempty"`
	// Start says the undo also starts the stack after it commits the files; a reverse proxy that was removed must
	// serve again.
	Start bool `json:"start,omitempty"`
}

var commitIDPattern = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

// readCommitted records what is committed of the files before the change.
func (st *stackHeadState) readCommitted(ctx context.Context) error {
	commit, open, err := stackService.Committed(ctx, recipe.StackRoot, stackPaths(st.Recipe, st.Files))
	if err == nil && !commitIDPattern.MatchString(commit) {
		err = fmt.Errorf("%s has no commit", recipe.StackRoot)
	}
	if err != nil {
		return Refusef("which files of the stack %s have a change that is not committed cannot be read, and an undo needs that: %v. "+
			"qhost changed nothing", st.Recipe, err)
	}
	st.Commit, st.Uncommitted = commit, nil
	for _, f := range st.Files {
		if slices.Contains(open, st.Recipe+"/"+f) {
			st.Uncommitted = append(st.Uncommitted, f)
		}
	}
	return nil
}

// committedBeforeRemoval is the state of a removal of the files names, of which existing are there. A file that is there
// with a change that is not committed refuses the removal, because the deploy service would refuse to stop the stack; so
// does one of the routes of a reverse proxy, which the undo of that failure would write over from the list of routes.
func committedBeforeRemoval(ctx context.Context, name string, names, existing []string) (stackHeadState, error) {
	st := stackHeadState{Recipe: name, Files: names}
	if err := st.readCommitted(ctx); err != nil {
		return st, err
	}
	var open []FileChange
	for _, f := range st.Uncommitted {
		if slices.Contains(existing, f) {
			open = append(open, FileChange{Path: recipe.StackDir(name) + "/" + f, Remove: true, Uncommitted: true})
		}
	}
	if p, ok := proxyOf(name); ok {
		changed, err := p.uncommittedRoutes(ctx)
		if err != nil {
			return st, err
		}
		open = append(open, changed...)
	}
	// A file that was deleted by hand comes back only in the repository.
	st.Files = slices.DeleteFunc(slices.Clone(names), func(f string) bool {
		return !slices.Contains(existing, f) && !slices.Contains(st.Uncommitted, f)
	})
	return st, refuseUncommitted(open)
}

// uncommittedRoutes are the files of the routes that differ from the list and whose change is not committed.
func (p proxy) uncommittedRoutes(ctx context.Context) (open []FileChange, err error) {
	changed, err := stackService.Changed(ctx, recipe.StackRoot, stackPaths(p.recipe, p.differingFiles()))
	for _, f := range changed {
		open = append(open, FileChange{Path: recipe.StackRoot + "/" + f, Remove: true, Uncommitted: true})
	}
	return open, err
}

// inverseStack is the undo of the parts that only the Stack block has.
func inverseStack(ps recipePartState) (Plan, error) {
	switch ps.Kind {
	case partStackFolder:
		if string(ps.State) == noFileState {
			return Plan{}, nil
		}
		return inverseCreateFolder(ps.State)
	case partStackSecrets:
		return Plan{}, nil
	case partStackFiles:
		return inverseStackFiles(ps.State)
	}
	if ps.Kind == partStackCommit && len(ps.State) == 0 {
		return Plan{}, nil
	}
	st, err := stackStateOf(ps)
	switch {
	case err != nil:
		return Plan{}, err
	case ps.Kind == partStackCommit && len(st.Uncommitted) > 0:
		return Plan{Commands: []Command{stackCommand(stepStackHold, st.Recipe, nil)}}, nil
	case ps.Kind == partStackHalt && st.Committed:
		return Plan{Sentence: "Stop the stack " + st.Recipe + " through the deploy service, if it runs.",
			Commands: []Command{stackCommand(stepStackStop, st.Recipe, nil)}}, nil
	case ps.Kind != partStackHead:
		return Plan{}, nil
	}
	return st.inverseHead(), nil
}

func stackStateOf(ps recipePartState) (st stackHeadState, err error) {
	if err := decodeState(ps.State, &st); err != nil {
		return st, err
	}
	if !recipe.NamePattern.MatchString(st.Recipe) || ps.Kind == partStackHead && len(st.Uncommitted) > 0 && !commitIDPattern.MatchString(st.Commit) {
		return st, errors.New("the recorded state of the stack is not usable")
	}
	return st, nil
}

func (st stackHeadState) inverseHead() Plan {
	plan := Plan{}
	if len(st.Files) > 0 {
		plan.Sentence, plan.Commands = st.commitBack()
	}
	if st.Start && len(st.Uncommitted) == 0 { // the deploy service refuses to run a stack with a change that is not committed
		plan.Sentence += " Start the stack " + st.Recipe + " with a run of the deploy service."
		plan.Commands = append(plan.Commands, stackCommand(stepStackStart, st.Recipe, nil))
	}
	if st.Created {
		plan.Sentence += " Release the source " + recipe.StackRoot + " and remove its folder if nothing but its .git is in it, because this change made it."
		plan.Commands = append(plan.Commands, Command{Argv: []string{stepStackRelease}, Builtin: true})
	}
	return plan
}

// commitBack brings the repository back to what was committed of the files before the change.
func (st stackHeadState) commitBack() (sentence string, cmds []Command) {
	files := st.Files
	if len(st.Uncommitted) > 0 {
		sentence = "Let the deploy service commit the files of the stack " + st.Recipe + " as they were committed before the change, without touching the folder."
		cmds = []Command{stackCommand(stepStackRestore, st.Recipe, append([]string{st.Commit}, st.Files...))}
		files = slices.DeleteFunc(slices.Clone(st.Files), func(f string) bool { return slices.Contains(st.Uncommitted, f) })
	} else {
		sentence = "Let the deploy service commit the files of the stack " + st.Recipe + " as they are now, so that the " +
			"repository matches the folder again. A stack that is put back stays stopped until 'qhost stack start'."
	}
	p, isProxy := proxyOf(st.Recipe)
	switch {
	case isProxy && !st.RoutesStay && (len(files) > 0 || p.installed()):
		sentence += " Where the proxy is back, the files of the routes are written from the list of routes as it is now." + p.differing()
		cmds = append(cmds, proxyRoutesCommand(verbProxy, p, files))
	case len(st.Uncommitted) == 0:
		cmds = []Command{stackCommand(stepStackCommit, st.Recipe, files)}
	}
	return sentence, cmds
}

// noteUncommitted tells in the plan of an undo, and in its result, which changes by hand stay as they were and that they
// hold the stack back. An entry that does not record them gets a warning in the plan. Such an undo first looks whether a
// file changed since, where it would stop halfway with the stack held back, and then holds the stack before anything
// else, so that it can be run again when a run under way takes too long.
func noteUncommitted(plan *Plan, parts []recipePartState) {
	var stay, unknown []string
	for i, ps := range parts {
		var st stackHeadState
		if ps.Kind != partStackHead || json.Unmarshal(ps.State, &st) != nil {
			continue
		}
		for _, f := range st.Uncommitted {
			stay = append(stay, recipe.StackDir(st.Recipe)+"/"+f)
		}
		if st.Commit == "" && len(st.Files) > 0 && !installsStack(parts[i+1:]) {
			unknown = append(unknown, st.Recipe)
		}
	}
	if len(unknown) > 0 {
		plan.Sentence += fmt.Sprintf(" Warning: the entry comes from an earlier release of qhost and does not tell whether a file of the stack %s had a change "+
			"by hand that was not committed. If one had, this undo commits it as well, and the deploy service rolls it out.", strings.Join(unknown, " and "))
	}
	if len(stay) == 0 {
		return
	}
	note := "These files had a change that was not committed before, and they keep it uncommitted: " + strings.Join(stay, ", ") + ". The deploy service does not " +
		"roll the stack out until you commit that change with 'qhost source commit' or give it up with 'qhost source discard'."
	plan.Sentence += " " + note
	plan.Notice = func() string { return note }
	plan.Capture = func(context.Context) (json.RawMessage, error) { return nil, unchangedSince(parts) }
	slices.SortStableFunc(plan.Commands, func(a, b Command) int { return holdFirst(a) - holdFirst(b) })
}

func holdFirst(c Command) int {
	if c.Builtin && c.Argv[0] == stepStackHold {
		return 0
	}
	return 1
}

// installsStack says that the parts after a head install its stack: they made its folder, so no file was there before.
func installsStack(after []recipePartState) bool {
	for _, ps := range after {
		if ps.Kind == partStackHead || ps.Kind == partStackFolder {
			return ps.Kind == partStackFolder
		}
	}
	return false
}

// unchangedSince refuses an undo that would stop at a file that is no longer as the change left it.
func unchangedSince(parts []recipePartState) error {
	for _, ps := range parts {
		var st fileState
		if ps.Kind != partFile && ps.Kind != partState || json.Unmarshal(ps.State, &st) != nil || st.After == nil || st.Left || st.unfinished() {
			continue
		}
		now, err := resultOf(st.Path)
		if err != nil {
			return err
		}
		if now.Exists != st.After.Exists || now.SHA256 != st.After.SHA256 {
			return Refusef("%s changed after the change, so it is not taken back. qhost changed nothing", st.Path)
		}
	}
	return nil
}

// runStackUndoStep runs "stack-hold <recipe>" and "stack-restore <recipe> <commit> <files...>".
func runStackUndoStep(argv []string, bad error) error {
	hold := argv[0] == stepStackHold
	if len(argv) < 2 || !recipe.NamePattern.MatchString(argv[1]) || hold != (len(argv) == 2) || !hold && len(argv) < 4 {
		return bad
	}
	ctx, cancel := context.WithTimeout(context.Background(), stackStepTimeout)
	defer cancel()
	name, guard := argv[1], recipe.StackDir(argv[1])+"/"+stackHoldFile
	var err error
	if hold {
		if err = writeFile(guard, []byte(stackHoldText), systemFileOps); err != nil {
			return err
		}
		err = stackService.Idle(ctx, recipe.StackRoot, name, name+"/"+stackHoldFile)
	} else {
		if !commitIDPattern.MatchString(argv[2]) || slices.ContainsFunc(argv[3:], func(f string) bool { return !recipe.ValidStackFile(f) }) {
			return bad
		}
		if err = stackService.Restore(ctx, recipe.StackRoot, argv[2], stackPaths(name, argv[3:])); err == nil {
			return removeStackHold(guard)
		}
	}
	if err != nil {
		if there, _ := resultOf(guard); there.Exists {
			return fmt.Errorf("%w. The deploy service starts no run of the stack %s while %s is there; that file tells how to go on", err, name, guard)
		}
	}
	return err
}

func removeStackHold(path string) error {
	dir, name, err := openParentDir(path)
	if errors.As(err, new(missingFolderError)) {
		return nil
	}
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	if err := unix.Unlinkat(dir, name, 0); err != nil && !errors.Is(err, unix.ENOENT) {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return unix.Fsync(dir)
}
