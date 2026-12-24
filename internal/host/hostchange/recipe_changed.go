package hostchange

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"

	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

const (
	stackCompose = "compose.yaml"
	stackEnv     = ".env"
)

// checked runs guard and then compares every file with what qhost last wrote to it. A file that was changed since and
// has no OptionReplaceChanged for its content refuses the action, with the difference of all such files, before
// anything runs. That one says only that a file differs, never who changed it.
func (f *recipeFiles) checked(guard func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error {
		if err := guard(ctx); err != nil {
			return err
		}
		st, err := readRecipeState()
		if err != nil {
			return err
		}
		stored := f.stored(st)
		f.readImages(stored)
		c := fileCheck{f: f, st: st, stored: stored, journal: sync.OnceValue(func() map[string]string { return writtenByJournal(ctx) }),
			secrets: f.knownSecrets(ctx)}
		var changed, given []FileChange
		for _, file := range f.list {
			ch, err := c.file(file)
			switch {
			case err != nil:
				return err
			case ch != nil && f.replace[ch.Path] == ch.Version:
				given = append(given, *ch)
			case ch != nil:
				changed = append(changed, *ch)
			}
		}
		if err := refuseChanged(f.markUncommitted(ctx, changed)); err != nil {
			return err
		}
		return refuseUncommitted(f.markUncommitted(ctx, given))
	}
}

// markUncommitted asks the deploy service which changes of files to remove are not committed. It is no reason to refuse
// that the service cannot be asked: the stop of the stack then says so.
func (f *recipeFiles) markUncommitted(ctx context.Context, changes []FileChange) []FileChange {
	root := recipe.StackRoot + "/"
	var names []string
	for _, c := range changes {
		if name, ok := strings.CutPrefix(c.Path, root); ok && c.Remove {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return changes
	}
	open, err := stackService.Changed(ctx, recipe.StackRoot, names)
	for i, c := range changes {
		changes[i].Uncommitted = err == nil && slices.Contains(open, strings.TrimPrefix(c.Path, root))
	}
	return changes
}

// ChangedByHand is the refusal that Apply would give because of files changed by hand, found without running anything;
// nil where Apply does not refuse for that reason. It is for a caller that must not spend something, as the approval of a
// proposal, on a change that cannot go on.
func (r *Runner) ChangedByHand(ctx context.Context, id string, args []string, secret []byte) *RefusedError {
	if !ChangesRecipeFiles(id) {
		return nil
	}
	j, err := r.jobOf(id, args, secret)
	if err != nil || j.plan.Capture == nil {
		return nil
	}
	ctx = context.WithValue(withRecipeVault(withActor(ctx, r.SudoUID), r.Vault), runnerKey{}, r)
	_, err = j.plan.Capture(ctx)
	if ref, ok := isRefusal(err); ok && len(ref.Changed) > 0 {
		return ref
	}
	return nil
}

// ChangesRecipeFiles says the action writes or removes files of a recipe, so it can refuse a change made by hand.
func ChangesRecipeFiles(id string) bool {
	return slices.Contains([]string{ActionRecipeInstall, ActionRecipeConfigure, ActionRecipeCorrect, ActionRecipeRemove, ActionProxySwitch}, id)
}

// refuseUncommitted refuses a removal before it runs that the deploy service would stop at, because taking it back would
// then commit the change.
func refuseUncommitted(given []FileChange) error {
	var open []FileChange
	var paths []string
	for _, c := range given {
		if c.Uncommitted {
			open, paths = append(open, c), append(paths, c.Path)
		}
	}
	if len(open) == 0 {
		return nil
	}
	return &RefusedError{Msg: "not committed, and the deploy service does not stop a stack with such a change: " + strings.Join(paths, ", ") +
		". Commit the change with qhost source commit or give it up with qhost source discard, then try again. qhost changed nothing",
		Changed: open}
}

func refuseChanged(changed []FileChange) error {
	if len(changed) == 0 {
		return nil
	}
	paths := make([]string, len(changed))
	for i, c := range changed {
		paths[i] = c.Path
	}
	return &RefusedError{Msg: "changed by hand, not as qhost writes it, and this change would lose that: " + strings.Join(paths, ", ") +
		". qhost changed nothing; it goes on only when a person has seen the difference and chooses to give that up", Changed: changed}
}

// fileCheck is what the check of the files of one action knows.
type fileCheck struct {
	f  *recipeFiles
	st recipe.State
	// stored are the files as this version of qhost writes them with the stored settings.
	stored map[string][]byte
	// journal holds the hashes of the files as the last change that stands wrote them.
	journal func() map[string]string
	secrets []string
}

// file reads the file, keeps its state for the write or the removal, and returns the change that the action would lose.
func (c fileCheck) file(file *recipeFile) (*FileChange, error) {
	f, path := c.f, file.path
	file.state = fileState{Path: path}
	if file.fresh {
		return nil, nil
	}
	stamp, err := fileStamp(path)
	if err != nil {
		return nil, err
	}
	st, err := captureFileOrMissingFolder(path)
	if err != nil || !st.Existed {
		return nil, err // a file that is gone is written new: nothing is lost
	}
	file.state = st
	remove := file.next == nil
	if !remove {
		file.next = f.images.KeepHigher(path, file.next, st.Content)
	}
	if (!remove && bytes.Equal(st.Content, file.next)) || c.untouched(file) {
		return nil, nil
	}
	if f.install && !c.known(path) {
		if _, container := f.rec.Stack(); container {
			return nil, Refusef("%s exists already and qhost did not write it; move it away, then try again", path)
		}
		return nil, Refusef("%s exists already; it belongs to a tool qhost does not lead, so take that over instead", path)
	}
	version := sha256Hex([]byte(stamp + "\n" + string(st.Content)))[:32]
	ours := file.next
	if remove {
		ours = f.images.KeepHigher(path, c.stored[path], st.Content)
	}
	return &FileChange{Path: path, Version: version, Remove: remove, Diff: maskedDiff(path, st.Content, ours, c.secrets)}, nil
}

// known says that qhost has a trace of the file: what it wrote, a change in the journal or the recipe itself.
func (c fileCheck) known(path string) bool {
	_, marked := c.st.Files[path]
	_, led := c.st.Recipes[c.f.rec.Name]
	return marked || led || c.journal()[path] != ""
}

// untouched says the file holds what qhost last wrote, apart from images that were raised since. A host whose state is
// older than these entries has none; there the journal proves it, or else the file must be what the recipe gives with
// the stored settings.
func (c fileCheck) untouched(file *recipeFile) bool {
	path, now := file.path, file.state.Content
	was := map[string]bool{}
	images := c.f.images.Of(path, c.stored[path])
	if mark, ok := c.st.Files[path]; ok {
		was[mark.SHA256], images = true, mark.Images
	} else {
		was[c.journal()[path]] = true
		for _, ours := range [][]byte{file.next, c.stored[path]} {
			if ours == nil {
				continue
			}
			for _, form := range recipe.Forms(ours) {
				was[sha256Hex(form)] = true
			}
		}
	}
	return was[sha256Hex(now)] || was[sha256Hex(c.f.images.WithoutRaises(path, now, images))]
}

// stored renders the files of the recipe with the settings of its entry; nil without an entry, or if its settings do not
// fit the recipe any more.
func (f *recipeFiles) stored(st recipe.State) map[string][]byte {
	e, ok := st.Recipes[f.rec.Name]
	if !ok {
		return nil
	}
	values, err := f.rec.Check(f.rec.Stored(e.Settings))
	if err != nil {
		return nil
	}
	files, err := f.rec.Files(f.backend, f.facts(values))
	if err != nil {
		return nil
	}
	out := map[string][]byte{}
	for _, r := range files {
		out[r.Path] = r.Content
	}
	return out
}

// readImages prepares the comparison of the images of a container recipe.
func (f *recipeFiles) readImages(stored map[string][]byte) {
	if _, ok := f.rec.Stack(); !ok {
		return
	}
	ours := func(name string) []byte {
		path := recipe.StackDir(f.rec.Name) + "/" + name
		for _, file := range f.list {
			if file.path == path && file.next != nil {
				return file.next
			}
		}
		return stored[path]
	}
	f.images = recipe.NewImages(ours(stackCompose), ours(stackEnv), f.stackFile(stackEnv))
}

// stackFile reads a file of the stack that need not be there; nil when it cannot be read.
func (f *recipeFiles) stackFile(name string) []byte {
	st, err := captureFileOrMissingFolder(recipe.StackDir(f.rec.Name) + "/" + name)
	if err != nil {
		return nil
	}
	return st.Content
}

// writtenByJournal are the hashes of the files as the last change of a recipe that stands wrote them, by path. A journal
// that cannot be read proves nothing.
func writtenByJournal(ctx context.Context) map[string]string {
	r, ok := ctx.Value(runnerKey{}).(*Runner)
	if !ok || r.Journal == nil {
		return nil
	}
	entries, err := r.Journal.List()
	if err != nil {
		return nil
	}
	out := map[string]string{}
	actions := []string{ActionRecipeInstall, ActionRecipeConfigure, ActionRecipeCorrect, ActionProxySwitch}
	for _, e := range entries { // newest first
		var js recipeJournalState
		if e.Result != ResultApplied || e.UndoneBy != "" || !slices.Contains(actions, e.Action) || json.Unmarshal(e.Previous, &js) != nil {
			continue
		}
		for _, p := range js.Parts {
			var st fileState
			if p.Kind != partFile || json.Unmarshal(p.State, &st) != nil || st.After == nil || !st.After.Exists {
				continue
			}
			if _, newer := out[st.Path]; !newer {
				out[st.Path] = st.After.SHA256
			}
		}
	}
	return out
}

// maskedDiff compares the file now with ours, with the lines that only the file has masked.
func maskedDiff(path string, now, ours []byte, secrets []string) []string {
	masked := maskLines(path, now, ours, secrets)
	diff := profile.Diff(now, ours)
	at := 0
	for i, l := range diff {
		switch l[0] {
		case '-':
			diff[i] = "-" + masked[at]
			at++
		case ' ':
			at++
		}
	}
	return diff
}
