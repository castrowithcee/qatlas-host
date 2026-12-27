package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

const (
	demoEnv = "srv/stacks/" + demoStack + "/box.env"
	handEnv = "X=1\nTOKEN_OF_THE_HAND=7\n"
	envPath = demoStack + "/box.env"
	holdRel = "srv/stacks/" + demoStack + "/" + stackHoldFile
)

func (f *fakeStacks) Committed(ctx context.Context, root string, files []string) (string, []string, error) {
	if f.noCommitted != nil {
		return "", nil, f.noCommitted
	}
	f.history = append(f.history, maps.Clone(f.committed))
	open, err := f.Changed(ctx, root, files)
	return fmt.Sprintf("%040x", len(f.history)), open, err
}

func (f *fakeStacks) Idle(ctx context.Context, root, _, guard string) error {
	if f.noIdle != nil {
		return f.noIdle
	}
	f.idle++
	if open, _ := f.Changed(ctx, root, []string{guard}); len(open) == 0 {
		return errors.New("nothing holds the stack")
	}
	return nil
}

func (f *fakeStacks) Restore(_ context.Context, _, commit string, files []string) error {
	if f.noRestore != nil {
		return f.noRestore
	}
	n, err := strconv.ParseInt(commit, 16, 64)
	if err != nil || n < 1 || int(n) > len(f.history) {
		return errors.New("no such commit")
	}
	for _, p := range files {
		if was, had := f.history[n-1][p]; had {
			f.committed[p] = was
		} else {
			delete(f.committed, p)
		}
	}
	return nil
}

// watcher lets the deploy service look at a stack after every step, as a poll may at any time: a stack without a change
// that is not committed runs with the files of its folder. It fails the test when a run would take the change by hand,
// and when a file goes back while a run could still be under way.
type watcher struct {
	Executor
	t     *testing.T
	f     *fakeStacks
	stack string
	hand  string
	// stopAt is the step the program dies at, counted from 1; none for 0.
	stopAt, steps int
}

func (e *watcher) Run(ctx context.Context, c Command) ([]byte, error) {
	if e.steps++; e.steps == e.stopAt {
		return nil, errors.New("the program ended here")
	}
	if c.Builtin && c.Argv[0] == stepFileRestore && strings.HasPrefix(c.Argv[1], e.f.root+"/"+e.stack+"/") && e.f.idle == 0 {
		e.t.Errorf("%s runs before the stack is held", c.Display())
	}
	out, err := e.Executor.Run(ctx, c)
	e.look(c.Display())
	return out, err
}

func (e *watcher) look(after string) {
	e.t.Helper()
	if len(e.f.dirty(e.stack)) > 0 {
		return
	}
	entries, _ := os.ReadDir(filepath.Join(e.f.root, e.stack))
	for _, d := range entries {
		if now, _ := e.f.content(e.stack + "/" + d.Name()); strings.Contains(now, e.hand) {
			e.t.Errorf("after %q a run takes the change by hand in %s", after, d.Name())
		}
	}
	for p, now := range e.f.committed {
		if strings.Contains(now, e.hand) {
			e.t.Errorf("after %q the change by hand is committed in %s", after, p)
		}
	}
}

// configureOverHand installs the demo stack, changes a file of it by hand without a commit and configures over it.
func configureOverHand(t *testing.T, args ...string) (*recipeWorld, *fakeStacks, Result) {
	t.Helper()
	w, f := newStackWorld(t)
	w.mustApply(ActionRecipeInstall, demoStack)
	w.write(demoEnv, handEnv)
	if err := os.Chmod(filepath.Join(w.root, demoEnv), 0o604); err != nil {
		t.Fatal(err)
	}
	args = append([]string{demoStack}, args...)
	shown := w.refused(ActionRecipeConfigure, args...)
	return w, f, w.mustApply(ActionRecipeConfigure, append(args, shown[0].Option())...)
}

// wantHandBack says that the change by hand lies in the folder again and is not committed, while the repository has the
// state before the change.
func wantHandBack(t *testing.T, w *recipeWorld, f *fakeStacks) {
	t.Helper()
	if got := w.file(demoEnv); got != handEnv {
		t.Errorf("the change by hand is %q", got)
	}
	if info, err := os.Stat(filepath.Join(w.root, demoEnv)); err != nil || info.Mode().Perm() != 0o604 {
		t.Errorf("permissions %v %v", info.Mode(), err)
	}
	if f.committed[envPath] != "X=1\n" || f.committed[demoStack+"/compose.yaml"] != "name: demo-box\n" {
		t.Errorf("committed %v", f.committed)
	}
	if w.file(holdRel) != "" {
		t.Error("the file that holds the stack stays")
	}
}

func TestUndoKeepsAChangeByHandUncommittedAndNoRunTakesIt(t *testing.T) {
	for name, args := range map[string][]string{
		"other settings": {"greet=2"},
		// The change writes what is committed already, so only the hold keeps the folder from being clean.
		"the committed settings": {"greet=1"},
	} {
		t.Run(name, func(t *testing.T) {
			w, f, res := configureOverHand(t, args...)
			plan, err := w.runner.PreviewUndo(res.Entry.ID)
			path := filepath.Join(w.root, demoEnv)
			if err != nil || !strings.Contains(plan.Sentence, "uncommitted: "+path+".") || !strings.Contains(plan.Sentence, "does not roll the stack out until") {
				t.Fatalf("the plan does not tell: %v %q", err, plan.Sentence)
			}
			w.runner.Exec = &watcher{Executor: w, t: t, f: f, stack: demoStack, hand: "TOKEN_OF_THE_HAND"}
			undo, err := w.runner.Undo(context.Background(), res.Entry.ID)
			if err != nil || undo.Entry.Result != ResultApplied || !strings.Contains(undo.Warning, path) {
				t.Fatalf("undo: %v %+v", err, undo)
			}
			wantHandBack(t, w, f)
			if shown := plan.Sentence + undo.Warning + strings.Join(undo.Entry.Commands, " "); strings.Contains(shown, "TOKEN_OF_THE_HAND") {
				t.Errorf("the undo shows the content of the file: %s", shown)
			}
		})
	}
}

func TestUndoThatEndsHalfwayLeavesTheStackHeldBack(t *testing.T) {
	for _, greet := range []string{"greet=1", "greet=2"} {
		for at := 1; ; at++ {
			w, f, res := configureOverHand(t, greet)
			e := &watcher{Executor: w, t: t, f: f, stack: demoStack, hand: "TOKEN_OF_THE_HAND", stopAt: at}
			w.runner.Exec = e
			undo, err := w.runner.Undo(context.Background(), res.Entry.ID)
			if err != nil {
				t.Fatal(err)
			}
			e.look("the end at step " + strconv.Itoa(at))
			if undo.Entry.Result == ResultApplied {
				if at < 5 {
					t.Fatalf("the undo has only %d steps", at-1)
				}
				break
			}
		}
	}
}

func TestChangeThatFailsPutsAChangeByHandBackUncommitted(t *testing.T) {
	for name, fail := range map[string]string{"at the commit": stepStackCommit, "after the commit": stepRecipeState} {
		t.Run(name, func(t *testing.T) {
			w, f := newStackWorld(t)
			w.mustApply(ActionRecipeInstall, demoStack)
			w.write(demoEnv, handEnv)
			if err := os.Chmod(filepath.Join(w.root, demoEnv), 0o604); err != nil {
				t.Fatal(err)
			}
			shown := w.refused(ActionRecipeConfigure, demoStack, "greet=2")
			w.runner.Exec = &watcher{Executor: &failAt{Executor: w, step: fail}, t: t, f: f, stack: demoStack, hand: "TOKEN_OF_THE_HAND"}
			f.idle = 1 // the change itself writes no file back
			res, err := w.apply(ActionRecipeConfigure, demoStack, "greet=2", shown[0].Option())
			if err != nil || res.Entry.Result != ResultRestored || !strings.Contains(res.Warning, filepath.Join(w.root, demoEnv)) {
				t.Fatalf("%v %+v", err, res)
			}
			wantHandBack(t, w, f)
			if f.idle != 2 {
				t.Errorf("%d waits for a run under way", f.idle-1)
			}
		})
	}
}

// failAt fails the first command that runs the step.
type failAt struct {
	Executor
	step string
}

func (e *failAt) Run(ctx context.Context, c Command) ([]byte, error) {
	if c.Argv[0] == e.step {
		e.step = ""
		return nil, errors.New("failed on purpose")
	}
	return e.Executor.Run(ctx, c)
}

// During an update of qhost the deploy service may still be the previous version, which knows no Restore.
func TestUndoWithAServiceThatCannotRestoreLeavesTheStackHeldBack(t *testing.T) {
	w, f, res := configureOverHand(t, "greet=2")
	f.noRestore = errors.New("unknown command")
	undo, err := w.runner.Undo(context.Background(), res.Entry.ID)
	if err != nil || undo.Entry.Result != ResultFailed || !strings.Contains(undo.Entry.Error, stackHoldFile) || undo.Warning != "" {
		t.Fatalf("%v %+v", err, undo)
	}
	if w.file(demoEnv) != handEnv || f.committed[envPath] != "X=2\n" || !slices.Contains(f.dirty(demoStack), demoStack+"/"+stackHoldFile) {
		t.Fatalf("file %q committed %v changes %v", w.file(demoEnv), f.committed, f.dirty(demoStack))
	}
}

func TestUndoCanRunAgainWhenARunUnderWayTookTooLong(t *testing.T) {
	w, f, res := configureOverHand(t, "greet=2")
	f.noIdle = errors.New("the deploy service still works on the stack")
	undo, err := w.runner.Undo(context.Background(), res.Entry.ID)
	if err != nil || undo.Entry.Result != ResultFailed || !strings.Contains(undo.Entry.Error, stackHoldFile) || w.file(demoEnv) != "X=2\n" {
		t.Fatalf("%v %+v", err, undo)
	}
	f.noIdle = nil
	w.undo(res.Entry.ID)
	wantHandBack(t, w, f)
}

// The files of a stack that was deleted by hand without a commit are still in the repository.
func TestUndoOfAnInstallLeavesFilesDeletedByHandInTheRepository(t *testing.T) {
	w, f := newStackWorld(t)
	if err := f.add(); err != nil {
		t.Fatal(err)
	}
	f.committed[envPath] = "OLD=1\n"
	res := w.mustApply(ActionRecipeInstall, demoStack)
	w.undo(res.Entry.ID)
	if w.file(demoEnv) != "" || !maps.Equal(f.committed, map[string]string{envPath: "OLD=1\n"}) {
		t.Fatalf("file %q committed %v", w.file(demoEnv), f.committed)
	}
}

func TestUndoBringsAFileBackThatWasDeletedByHandOnlyInTheRepository(t *testing.T) {
	w, f := newStackWorld(t)
	w.mustApply(ActionRecipeInstall, demoStack)
	if err := os.Remove(filepath.Join(w.root, demoEnv)); err != nil {
		t.Fatal(err)
	}
	res := w.mustApply(ActionRecipeConfigure, demoStack, "greet=2")
	w.undo(res.Entry.ID)
	if _, err := os.Lstat(filepath.Join(w.root, demoEnv)); err == nil || f.committed[envPath] != "X=1\n" {
		t.Fatalf("file %v committed %v", err, f.committed)
	}
}

func TestUndoRefusesBeforeItHoldsTheStackWhenAFileChangedSince(t *testing.T) {
	w, f, res := configureOverHand(t, "greet=2")
	w.write(demoEnv, "X=3\n")
	calls := len(w.calls)
	_, err := w.runner.Undo(context.Background(), res.Entry.ID)
	if _, refused := isRefusal(err); !refused || len(w.calls) != calls || f.idle != 0 || w.file(holdRel) != "" {
		t.Fatalf("%v, ran %v", err, w.calls[calls:])
	}
}

func TestConfigureRefusesWhenItCannotReadWhatIsCommitted(t *testing.T) {
	w, f := newStackWorld(t)
	w.mustApply(ActionRecipeInstall, demoStack)
	calls := len(w.calls)
	f.noCommitted = errors.New("the deploy service is not running")
	_, err := w.apply(ActionRecipeConfigure, demoStack, "greet=2")
	if _, refused := isRefusal(err); !refused || len(w.calls) != calls {
		t.Fatalf("%v, ran %v", err, w.calls[calls:])
	}
}

// earlierRelease takes out of the entry what this release added.
func (w *recipeWorld) earlierRelease(id string) {
	w.t.Helper()
	e, err := w.runner.Journal.Get(id)
	if err != nil {
		w.t.Fatal(err)
	}
	var js recipeJournalState
	if err := json.Unmarshal(e.Previous, &js); err != nil {
		w.t.Fatal(err)
	}
	for i, p := range js.Parts {
		switch p.Kind {
		case partStackCommit:
			js.Parts[i].State = nil
		case partStackHead:
			var st stackHeadState
			if err := json.Unmarshal(p.State, &st); err != nil {
				w.t.Fatal(err)
			}
			st.Commit, st.Uncommitted, st.RoutesStay = "", nil, false
			js.Parts[i].State, _ = json.Marshal(st)
		}
	}
	e.Previous, _ = json.Marshal(js)
	if err := w.runner.Journal.Write(e); err != nil {
		w.t.Fatal(err)
	}
}

func TestEntryOfAnEarlierReleaseWarnsAndCommitsTheFilesOfTheFolder(t *testing.T) {
	w, f, res := configureOverHand(t, "greet=2")
	w.earlierRelease(res.Entry.ID)
	plan, err := w.runner.PreviewUndo(res.Entry.ID)
	if err != nil || !strings.Contains(plan.Sentence, "earlier release") || !strings.Contains(plan.Sentence, "commits it as well") {
		t.Fatalf("%v %q", err, plan.Sentence)
	}
	w.undo(res.Entry.ID)
	if w.file(demoEnv) != handEnv || f.committed[envPath] != handEnv || f.idle != 0 {
		t.Fatalf("file %q committed %v", w.file(demoEnv), f.committed)
	}

	w, _ = newStackWorld(t)
	res = w.mustApply(ActionRecipeInstall, demoStack) // had no file before, so there is nothing to warn of
	w.earlierRelease(res.Entry.ID)
	if plan, err := w.runner.PreviewUndo(res.Entry.ID); err != nil || strings.Contains(plan.Sentence, "earlier release") {
		t.Fatalf("%v %q", err, plan.Sentence)
	}
}

func TestUndoOfAReverseProxyKeepsChangesByHandUncommitted(t *testing.T) {
	w, f, _ := newSwitchWorld(t)
	const mark = "# by hand\n"
	hand := func(name string) string {
		content := w.file(traefikDir+name) + mark
		w.write(traefikDir+name, content)
		return content
	}
	route := hand("dynamic/qhost-app.example.org.yml")
	compose := hand("compose.yaml")
	was := maps.Clone(f.committed)
	shown := w.refused(ActionRecipeConfigure, recipe.TraefikRecipeName, "acme-email=a@example.org")
	res := w.mustApply(ActionRecipeConfigure, recipe.TraefikRecipeName, "acme-email=a@example.org", shown[0].Option())
	w.runner.Exec = &watcher{Executor: w.runner.Exec, t: t, f: f, stack: recipe.TraefikRecipeName, hand: mark}
	w.undo(res.Entry.ID)
	if w.file(traefikDir+"compose.yaml") != compose || w.file(traefikDir+"dynamic/qhost-app.example.org.yml") != route {
		t.Error("a change by hand is gone")
	}
	if !maps.Equal(f.committed, was) {
		t.Errorf("committed %v, want %v", f.committed, was)
	}
}

// The deploy service would not stop such a stack, and the undo of that failure must not touch the change.
func TestRemovalAndSwitchOfAProxyRefuseAFileWithAChangeThatIsNotCommitted(t *testing.T) {
	for _, name := range []string{"dynamic/qhost-app.example.org.yml", "compose.yaml"} {
		for _, args := range [][]string{{ActionRecipeRemove, recipe.TraefikRecipeName}, {ActionProxySwitch, recipe.CaddyRecipeName}} {
			w, f, _ := newSwitchWorld(t)
			ours := w.file(traefikDir + name)
			if name == "compose.yaml" { // a raised image is no change by hand to the check of the files
				w.write(traefikDir+name, raiseImage(t, ours))
			} else {
				w.write(traefikDir+name, ours+"# by hand\n")
			}
			now, committed := w.file(traefikDir+name), maps.Clone(f.committed)
			if got := w.refused(args[0], args[1:]...); len(got) != 1 || !strings.HasSuffix(got[0].Path, name) || !got[0].Uncommitted {
				t.Errorf("%v with %s: %+v", args, name, got)
			}
			if w.file(traefikDir+name) != now || !maps.Equal(f.committed, committed) {
				t.Errorf("%v with %s changed something", args, name)
			}
		}
	}
}

// raiseImage raises the last number of the tag of the first image.
func raiseImage(t *testing.T, compose string) string {
	t.Helper()
	_, after, ok := strings.Cut(compose, "image: ")
	image, _, _ := strings.Cut(after, "\n")
	i := strings.LastIndex(image, ".")
	if !ok || i < 0 {
		t.Fatalf("no image with a version in:\n%s", compose)
	}
	return strings.Replace(compose, image, image[:i]+".9999", 1)
}
