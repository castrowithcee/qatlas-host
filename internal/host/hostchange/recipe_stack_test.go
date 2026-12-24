package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// fakeStacks stands in for the deploy service: a repository of the files below the stack root, whose committed
// content is what the commits recorded.
type fakeStacks struct {
	root      string
	bound     bool
	committed map[string]string // path below root to content; a path that is not there is not committed
	commits   [][]string
	// confirmed are the stacks whose commit said that a person confirmed them.
	confirmed  []string
	stopped    []string
	failCommit bool
	boundErr   error
	secrets    map[string]string
	deployed   []string
	// joins records "stack/service" of each JoinProxyNetwork; joinState is the state it answers, "file" when empty.
	joins     []string
	joinState string
	joinErr   error
	// history holds what was committed at each commit that Committed named.
	history []map[string]string
	// noCommitted, noRestore and noIdle are the errors of Committed, Restore and Idle; idle counts the calls of Idle.
	noCommitted, noRestore, noIdle error
	idle                           int
}

var currentFake *fakeStacks

func (f *fakeStacks) add() error {
	f.bound = true
	return os.MkdirAll(filepath.Join(f.root, ".git"), 0o750)
}

func (f *fakeStacks) content(path string) (string, bool) {
	b, err := os.ReadFile(filepath.Join(f.root, path))
	return string(b), err == nil
}

func (f *fakeStacks) Bound(context.Context, string) (bool, error) { return f.bound, f.boundErr }

func (f *fakeStacks) SetSecret(_ context.Context, _, key, value string) error {
	f.secrets[key] = value
	return nil
}

func (f *fakeStacks) JoinProxyNetwork(_ context.Context, stack, service string) (string, error) {
	if f.joinErr != nil {
		return "", f.joinErr
	}
	f.joins = append(f.joins, stack+"/"+service)
	if f.joinState == "" {
		return "file", nil
	}
	return f.joinState, nil
}

func (f *fakeStacks) Start(ctx context.Context, name string) error { return f.Deploy(ctx, name) }

func (f *fakeStacks) Deploy(_ context.Context, name string) error {
	f.deployed = append(f.deployed, name)
	return nil
}

func (f *fakeStacks) Changed(_ context.Context, _ string, files []string) ([]string, error) {
	var out []string
	for _, p := range files {
		now, there := f.content(p)
		was, had := f.committed[p]
		if there != had || now != was {
			out = append(out, p)
		}
	}
	return out, nil
}

func (f *fakeStacks) Commit(ctx context.Context, root string, files []string, confirmed bool) error {
	changed, _ := f.Changed(ctx, root, files)
	if len(changed) == 0 {
		return nil
	}
	if f.failCommit {
		return errors.New("the service refused the commit")
	}
	for _, p := range changed {
		if now, there := f.content(p); there {
			f.committed[p] = now
		} else {
			delete(f.committed, p)
		}
	}
	f.commits = append(f.commits, changed)
	if stack, _, _ := strings.Cut(changed[0], "/"); confirmed {
		f.confirmed = append(f.confirmed, stack)
	}
	return nil
}

// dirty lists the changes of the stack that are not committed, which keep it out of every run.
func (f *fakeStacks) dirty(name string) []string {
	var files []string
	entries, _ := os.ReadDir(filepath.Join(f.root, name))
	for _, e := range entries {
		if e.Name() != "data" && e.Name() != secretsFile { // the service leaves these out of the changes
			files = append(files, name+"/"+e.Name())
		}
	}
	for p := range f.committed {
		if strings.HasPrefix(p, name+"/") {
			files = append(files, p)
		}
	}
	changed, _ := f.Changed(context.Background(), f.root, files)
	return changed
}

// Stop refuses a stack with uncommitted changes, as the deploy service does: it skips such a stack.
func (f *fakeStacks) Stop(_ context.Context, name string) error {
	if len(f.dirty(name)) > 0 {
		return errors.New("the stack has local changes in the working copy and is skipped")
	}
	f.stopped = append(f.stopped, name)
	return nil
}

func (f *fakeStacks) Release(context.Context, string) error {
	f.bound = false
	return nil
}

// qhostCall is what the fake host does for a call of qhost itself.
func (w *recipeWorld) qhostCall(argv []string) error {
	if argv[1] == "deploy-service" {
		currentFake.boundErr = nil // the service runs after its setup
		return nil
	}
	if argv[1] == "source" {
		return currentFake.add()
	}
	return nil
}

const demoStack = "demo-box"

// stackConflict is what the Conflict check of the demo box answers.
var stackConflict error

// newStackWorld is a recipeWorld that also knows the container recipe demo-box, with a stack root below its tree.
func newStackWorld(t *testing.T) (*recipeWorld, *fakeStacks) {
	t.Helper()
	w := newRecipeWorld(t)
	box := recipe.Recipe{
		Name: demoStack, Title: recipe.Text{EN: "Demo box", DE: "Demo-Box"}, Summary: recipe.Text{EN: "A box.", DE: "Eine Box."},
		Settings: []recipe.Setting{
			{Key: "greet", Kind: tui.FieldText, Default: "1", Label: recipe.Text{EN: "Greet", DE: "Gruß"}, Help: recipe.Text{EN: "Greet.", DE: "Gruß."}},
			{Key: "box-token", Kind: tui.FieldMasked, Label: recipe.Text{EN: "Token", DE: "Token"}, Help: recipe.Text{EN: "Secret.", DE: "Geheim."}},
		},
		Steps: []recipe.Step{recipe.Stack{Files: []recipe.StackFile{{Name: "compose.yaml", Template: "c"}, {Name: "box.env", Template: "e"}},
			Conflict: func() error { return stackConflict }}},
		Templates: fstest.MapFS{"c": {Data: []byte("name: demo-box\n")}, "e": {Data: []byte("X={{.greet}}\n")}},
	}
	reg, err := recipe.NewRegistry(w.recipe, box)
	if err != nil {
		t.Fatal(err)
	}
	r := NewRegistry()
	if err := RegisterRecipeActions(r, RecipeHost{Env: w.env, Services: hostservices.Reader{Exec: w.sd.show}, Recipes: reg}); err != nil {
		t.Fatal(err)
	}
	w.runner.Registry = r
	oldRoot, oldSvc, oldDocker, oldNets := recipe.StackRoot, stackService, dockerInstalled, listDockerNetworks
	listDockerNetworks = func(context.Context) ([]dockerNetwork, error) { return nil, nil }
	f := &fakeStacks{root: filepath.Join(w.root, "srv", "stacks"), committed: map[string]string{}, secrets: map[string]string{}}
	recipe.StackRoot, stackService, currentFake, dockerInstalled = f.root, f, f, func() bool { return true }
	t.Cleanup(func() {
		recipe.StackRoot, stackService, currentFake, dockerInstalled, listDockerNetworks = oldRoot, oldSvc, nil, oldDocker, oldNets
	})
	return w, f
}

func (w *recipeWorld) stackFile(name string) string {
	return w.file("srv/stacks/" + demoStack + "/" + name)
}

func TestStackInstallCreatesTheSourceWritesTheFilesAndCommits(t *testing.T) {
	w, f := newStackWorld(t)
	res := w.mustApply(ActionRecipeInstall, demoStack)
	if w.stackFile("compose.yaml") != "name: demo-box\n" || w.stackFile("box.env") != "X=1\n" || !f.bound {
		t.Fatalf("host after install: %q %q bound=%v", w.stackFile("compose.yaml"), w.stackFile("box.env"), f.bound)
	}
	if len(f.commits) != 1 || strings.Join(f.commits[0], " ") != demoStack+"/compose.yaml "+demoStack+"/box.env" {
		t.Fatalf("commits %v", f.commits)
	}
	if e := w.state().Recipes[demoStack]; e.Origin != recipe.OriginInstalled || len(e.Packages) != 0 {
		t.Fatalf("state entry %+v", e)
	}
	if !res.Entry.Reversible || len(w.aptCalls()) != 0 {
		t.Fatalf("entry %+v apt %v", res.Entry, w.aptCalls())
	}
	if len(f.stopped) != 0 || strings.Join(f.confirmed, " ") != demoStack {
		t.Fatalf("an install stopped %v and confirmed %v", f.stopped, f.confirmed)
	}
}

func TestStackInstallRefusesWhenTheConflictCheckSaysAToolIsThere(t *testing.T) {
	w, f := newStackWorld(t)
	stackConflict = errors.New("a client is running already")
	t.Cleanup(func() { stackConflict = nil })
	_, err := w.apply(ActionRecipeInstall, demoStack)
	var refused *RefusedError
	if !errors.As(err, &refused) || !strings.Contains(err.Error(), "a client is running already") || f.bound || len(w.calls) != 0 {
		t.Fatalf("err %v, bound %v, calls %v", err, f.bound, w.calls)
	}
	if _, statErr := os.Stat(f.root); statErr == nil {
		t.Fatal("the source folder was made")
	}
}

func TestStackInstallKeepsASourceThatIsBoundAlready(t *testing.T) {
	w, f := newStackWorld(t)
	if err := os.MkdirAll(filepath.Join(f.root, ".git"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(f.root, "other-stack"), 0o750); err != nil {
		t.Fatal(err)
	}
	f.bound = true
	w.mustApply(ActionRecipeInstall, demoStack)
	for _, c := range w.calls {
		if strings.Contains(c, "source add") {
			t.Fatalf("the source was added again: %v", w.calls)
		}
	}
}

func TestStackInstallRefusesAFolderThatHoldsForeignContent(t *testing.T) {
	for name, fill := range map[string]func(root string) error{
		"a file":            func(root string) error { return os.WriteFile(filepath.Join(root, "notes.txt"), []byte("mine"), 0o640) },
		"no git folder":     func(root string) error { return os.Mkdir(filepath.Join(root, "app"), 0o750) },
		"a file instead":    func(root string) error { return os.RemoveAll(root) },
		"a stack of the id": func(root string) error { return os.MkdirAll(filepath.Join(root, demoStack, "data"), 0o750) },
	} {
		w, f := newStackWorld(t)
		if err := os.MkdirAll(f.root, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := fill(f.root); err != nil {
			t.Fatal(err)
		}
		if name == "a file instead" {
			if err := os.WriteFile(f.root, []byte("x"), 0o640); err != nil {
				t.Fatal(err)
			}
		}
		if name == "a stack of the id" {
			if err := os.Mkdir(filepath.Join(f.root, ".git"), 0o750); err != nil {
				t.Fatal(err)
			}
			f.bound = true
		}
		res, err := w.apply(ActionRecipeInstall, demoStack)
		var refused *RefusedError
		if !errors.As(err, &refused) {
			t.Fatalf("%s: install was not refused: %v %+v", name, err, res.Entry)
		}
		if f.bound && name != "a stack of the id" || len(w.calls) != 0 || len(f.commits) != 0 {
			t.Fatalf("%s: something ran: %v %v", name, w.calls, f.commits)
		}
		if _, ok := w.state().Recipes[demoStack]; ok {
			t.Fatalf("%s: the state lists the recipe", name)
		}
	}
}

func TestStackInstallUsesAnEmptyStackFolder(t *testing.T) {
	w, f := newStackWorld(t)
	if err := os.MkdirAll(filepath.Join(f.root, demoStack), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(f.root, ".git"), 0o750); err != nil {
		t.Fatal(err)
	}
	f.bound = true
	w.mustApply(ActionRecipeInstall, demoStack)
	if w.stackFile("compose.yaml") == "" {
		t.Fatal("no compose file")
	}
}

func TestStackInstallThatCannotCommitIsTakenBack(t *testing.T) {
	w, f := newStackWorld(t)
	f.failCommit = true
	res, err := w.apply(ActionRecipeInstall, demoStack)
	if err != nil || res.Entry.Result != ResultRestored {
		t.Fatalf("result %v %+v", err, res.Entry)
	}
	if w.stackFile("compose.yaml") != "" || len(f.commits) != 0 {
		t.Fatalf("files stay: %q commits %v", w.stackFile("compose.yaml"), f.commits)
	}
	// A stack that was never committed is not stopped, and the source this change made is gone again.
	if _, err := os.Lstat(f.root); err == nil || f.bound || len(f.stopped) != 0 {
		t.Fatalf("the host is not as before: root %v bound %v stopped %v", err, f.bound, f.stopped)
	}
	if _, ok := w.state().Recipes[demoStack]; ok {
		t.Fatal("the state lists the recipe")
	}
}

func TestStackRemoveStopsTheStackRemovesItsFilesAndKeepsItsData(t *testing.T) {
	w, f := newStackWorld(t)
	w.mustApply(ActionRecipeInstall, demoStack)
	data := filepath.Join(f.root, demoStack, "data")
	if err := os.WriteFile(data, []byte("certs"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.mustApply(ActionRecipeRemove, demoStack)
	if w.stackFile("compose.yaml") != "" || w.stackFile("box.env") != "" || w.stackFile("data") != "certs" {
		t.Fatalf("files after remove: %q %q %q", w.stackFile("compose.yaml"), w.stackFile("box.env"), w.stackFile("data"))
	}
	if len(f.stopped) != 1 || f.stopped[0] != demoStack || len(f.committed) != 0 || len(f.commits) != 2 {
		t.Fatalf("stopped %v committed %v commits %v", f.stopped, f.committed, f.commits)
	}
	if _, ok := w.state().Recipes[demoStack]; ok {
		t.Fatal("the state lists the recipe")
	}
}

// A proxy stack holds more than the recipe wrote: committed route files and an override with networks, the
// certificates in data and the list of routes at the root. Its removal takes only the recipe's files away.
func TestStackRemoveOfAProxyKeepsItsRoutesOverrideAndData(t *testing.T) {
	w, f := newStackWorld(t)
	w.mustApply(ActionRecipeInstall, demoStack)
	kept := map[string]string{
		demoStack + "/dynamic/qhost-a.example.test.yml": "http: {}\n",
		demoStack + "/compose.override.yaml":            "services: {}\n",
		".qhost/routes.json":                            "{}\n",
		demoStack + "/data/acme.json":                   "certs",
	}
	for p, content := range kept {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(f.root, p)), 0o750); err != nil {
			t.Fatal(err)
		}
		writeBlob(t, filepath.Join(f.root, p), []byte(content), 0o640)
		f.committed[p] = content
	}
	delete(f.committed, demoStack+"/data/acme.json") // the service leaves data out of Git
	w.mustApply(ActionRecipeRemove, demoStack)
	if w.stackFile("compose.yaml") != "" || w.stackFile("box.env") != "" || len(f.committed) != 3 {
		t.Fatalf("after remove: %q %q, committed %v", w.stackFile("compose.yaml"), w.stackFile("box.env"), f.committed)
	}
	for p, content := range kept {
		if now, _ := f.content(p); now != content {
			t.Fatalf("%s after remove: %q", p, now)
		}
	}
	if len(f.stopped) != 1 || len(f.commits) != 2 || strings.Join(f.commits[1], " ") != demoStack+"/compose.yaml "+demoStack+"/box.env" {
		t.Fatalf("stopped %v commits %v", f.stopped, f.commits)
	}
	if _, ok := w.state().Recipes[demoStack]; ok {
		t.Fatal("the state lists the recipe")
	}
}

func TestStackRemoveToleratesAFileThatIsGone(t *testing.T) {
	w, f := newStackWorld(t)
	w.mustApply(ActionRecipeInstall, demoStack)
	if err := os.Remove(filepath.Join(f.root, demoStack, "box.env")); err != nil {
		t.Fatal(err)
	}
	delete(f.committed, demoStack+"/box.env") // the admin committed the deletion; the service skips a stack with local changes
	w.mustApply(ActionRecipeRemove, demoStack)
	if len(f.committed) != 0 {
		t.Fatalf("committed %v", f.committed)
	}
}

func TestStackUndoOfInstallStopsRemovesAndCommits(t *testing.T) {
	w, f := newStackWorld(t)
	res := w.mustApply(ActionRecipeInstall, demoStack)
	undo, err := w.runner.Undo(context.Background(), res.Entry.ID)
	if err != nil || undo.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, undo.Entry)
	}
	if w.stackFile("compose.yaml") != "" || len(f.committed) != 0 || len(f.stopped) != 1 {
		t.Fatalf("after undo: %q committed %v stopped %v", w.stackFile("compose.yaml"), f.committed, f.stopped)
	}
	if _, ok := w.state().Recipes[demoStack]; ok {
		t.Fatal("the state lists the recipe")
	}
}

func TestStackUndoOfRemoveRestoresAndCommitsTheFiles(t *testing.T) {
	w, f := newStackWorld(t)
	w.mustApply(ActionRecipeInstall, demoStack)
	res := w.mustApply(ActionRecipeRemove, demoStack)
	f.confirmed = nil
	undo, err := w.runner.Undo(context.Background(), res.Entry.ID)
	if err != nil || undo.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, undo.Entry)
	}
	if w.stackFile("compose.yaml") != "name: demo-box\n" || len(f.committed) != 2 || strings.Join(f.confirmed, " ") != demoStack {
		t.Fatalf("after undo: %q committed %v confirmed %v", w.stackFile("compose.yaml"), f.committed, f.confirmed)
	}
}

func TestStackRecipeIsNotTakenOver(t *testing.T) {
	w, _ := newStackWorld(t)
	if _, err := w.apply(ActionRecipeTakeOver, demoStack); err == nil {
		t.Error("take-over was accepted")
	}
}

func TestEveryStackCommandBelongsToABlock(t *testing.T) {
	w, _ := newStackWorld(t)
	for _, id := range []string{ActionRecipeInstall, ActionRecipeRemove, ActionRecipeConfigure} {
		plan, err := w.runner.Registry.Describe(id, []string{demoStack}, nil)
		if err != nil || len(plan.Commands) == 0 {
			t.Fatalf("%s: %v", id, err)
		}
		for _, c := range plan.Commands {
			if !isBlockCommand(c) {
				t.Errorf("%s runs %q, which is no block", id, c.Display())
			}
		}
	}
}

func TestStackStepsRefuseWrongArguments(t *testing.T) {
	for _, argv := range [][]string{
		{stepStackCommit}, {stepStackCommit, "demo-box"}, {stepStackCommit, "demo-box", "../x"}, {stepStackCommit, "Bad Name", "a"},
		{stepStackHold}, {stepStackHold, "demo-box", "a"}, {stepStackHold, "../x"}, {stepStackRestore, "demo-box", strings.Repeat("a", 40)},
		{stepStackRestore, "demo-box", "main", "a"}, {stepStackRestore, "demo-box", strings.Repeat("a", 40), "../x"}, {stepStackStop, "demo-box", "a"}, {stepStackStop}, {stepStackStart, "demo-box", "a"}, {stepStackStart},
	} {
		if err := runStackStep(Command{Argv: argv, Builtin: true}); err == nil || errors.Is(err, errNoStackService) {
			t.Errorf("%v: %v", argv, err)
		}
	}
}

// A recipe that comes back with the files of its last run gets no run from the commit alone, so the install starts one.
func TestStackInstallAfterTheRemovalStartsOneRun(t *testing.T) {
	w, f := newStackWorld(t)
	w.mustApply(ActionRecipeInstall, demoStack)
	w.mustApply(ActionRecipeRemove, demoStack)
	f.deployed = nil
	plan, err := w.runner.Registry.Preview(ActionRecipeInstall, []string{demoStack})
	if err != nil || !strings.Contains(plan.Sentence, "A run is started too") || !strings.Contains(commandsText(plan.Commands), stepStackStart+" "+demoStack) {
		t.Fatalf("the preview does not tell of the run: %v %q", err, plan.Sentence)
	}
	w.mustApply(ActionRecipeInstall, demoStack)
	if len(f.deployed) != 1 || f.deployed[0] != demoStack {
		t.Fatalf("runs after the install: %v, want one of %s", f.deployed, demoStack)
	}
}

func TestStackInstallNamesDockerWhenItIsMissing(t *testing.T) {
	w, f := newStackWorld(t)
	dockerInstalled = func() bool { return false }
	_, err := w.apply(ActionRecipeInstall, demoStack)
	var refused *RefusedError
	if !errors.As(err, &refused) || !strings.Contains(err.Error(), "software install docker") || f.bound || len(w.calls) != 0 {
		t.Fatalf("err %v, bound %v, calls %v", err, f.bound, w.calls)
	}
}

func TestStackInstallNamesTheDeploymentSetupWhenTheServiceIsOff(t *testing.T) {
	w, f := newStackWorld(t)
	f.boundErr = errors.New("the deploy service is not running")
	_, err := w.apply(ActionRecipeInstall, demoStack)
	var refused *RefusedError
	if !errors.As(err, &refused) || !strings.Contains(err.Error(), OptionEnableDeploy) || len(w.calls) != 0 {
		t.Fatalf("err %v, calls %v", err, w.calls)
	}
	if _, statErr := os.Stat(f.root); statErr == nil {
		t.Fatal("the source folder was made")
	}
}

func TestStackInstallWithEnableDeploySetsUpTheServiceFirst(t *testing.T) {
	w, f := newStackWorld(t)
	f.boundErr = errors.New("the deploy service is not running")
	plan, err := w.runner.Registry.Describe(ActionRecipeInstall, []string{demoStack, OptionEnableDeploy}, nil)
	if err != nil || !strings.Contains(plan.Sentence, "deploy-service setup") {
		t.Fatalf("plan: %v %q", err, plan.Sentence)
	}
	w.mustApply(ActionRecipeInstall, demoStack, OptionEnableDeploy)
	var qhost []string
	for _, c := range w.calls {
		if strings.HasPrefix(c, qhostProgram) {
			qhost = append(qhost, strings.TrimPrefix(c, qhostProgram+" "))
		}
	}
	want := []string{"deploy-service setup --confirm --yes", "area on deploy", "source add " + f.root + " --yes"}
	if strings.Join(qhost, "|") != strings.Join(want, "|") || w.stackFile("compose.yaml") == "" || len(f.commits) != 1 {
		t.Fatalf("qhost calls %v, commits %v", qhost, f.commits)
	}
}

func TestStackInstallWithEnableDeploySkipsASetupThatIsDone(t *testing.T) {
	w, _ := newStackWorld(t)
	w.mustApply(ActionRecipeInstall, demoStack, OptionEnableDeploy)
	for _, c := range w.calls {
		if strings.Contains(c, "deploy-service") || strings.Contains(c, "area on") {
			t.Fatalf("the setup ran: %v", w.calls)
		}
	}
}

func TestEnableDeployIsForContainerRecipesOnly(t *testing.T) {
	w, _ := newStackWorld(t)
	if _, err := w.apply(ActionRecipeInstall, "demo-tool", OptionEnableDeploy); err == nil {
		t.Fatal("the option was accepted for a recipe that is no container")
	}
	if _, err := w.apply(ActionRecipeConfigure, demoStack, OptionEnableDeploy); err == nil {
		t.Fatal("configure accepted the option")
	}
}

func TestStackConfigureRewritesTheFilesAndCommitsThem(t *testing.T) {
	w, f := newStackWorld(t)
	w.mustApply(ActionRecipeInstall, demoStack)
	w.mustApply(ActionRecipeConfigure, demoStack, "greet=2")
	if w.stackFile("box.env") != "X=2\n" || w.state().Recipes[demoStack].Settings["greet"] != "2" {
		t.Fatalf("box.env %q state %+v", w.stackFile("box.env"), w.state().Recipes[demoStack])
	}
	if len(f.commits) != 2 || strings.Join(f.commits[1], " ") != demoStack+"/box.env" || f.committed[demoStack+"/box.env"] != "X=2\n" {
		t.Fatalf("commits %v", f.commits)
	}
}

func TestStackConfigureUndoCommitsTheOldFilesAgain(t *testing.T) {
	w, f := newStackWorld(t)
	w.mustApply(ActionRecipeInstall, demoStack)
	res := w.mustApply(ActionRecipeConfigure, demoStack, "greet=2")
	if undo, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil || undo.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, undo.Entry)
	}
	if w.stackFile("box.env") != "X=1\n" || f.committed[demoStack+"/box.env"] != "X=1\n" {
		t.Fatalf("after undo: %q %v", w.stackFile("box.env"), f.committed)
	}
}

func TestStackSecretsGoToTheServiceAndNeverIntoTheJournal(t *testing.T) {
	w, f := newStackWorld(t)
	value := strings.Repeat("v", 4) + t.Name() // made at run time, so that no fixed secret-like value is in the repository
	ctx := WithRecipeSecrets(context.Background(), map[string]string{"box-token": value})
	res, err := w.runner.Apply(ctx, ActionRecipeInstall, []string{demoStack}, nil)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("install: %v %+v", err, res.Entry)
	}
	if f.secrets["BOX_TOKEN"] != value || len(f.deployed) != 1 {
		t.Fatalf("secrets %v deployed %v", f.secrets, f.deployed)
	}
	journal := strings.Join(res.Entry.Commands, "\n") + string(res.Entry.Previous) + res.Entry.Sentence
	if strings.Contains(journal, value) || strings.Contains(w.state().Recipes[demoStack].Settings["box-token"], value) {
		t.Fatal("the secret reached the journal or the state")
	}
}

func TestStackWithoutGivenSecretsWritesNone(t *testing.T) {
	w, f := newStackWorld(t)
	w.mustApply(ActionRecipeInstall, demoStack)
	if len(f.secrets) != 0 || len(f.deployed) != 1 {
		t.Fatalf("secrets %v deployed %v", f.secrets, f.deployed)
	}
}

func TestStackReleaseLeavesASourceThatHoldsMoreThanItsGit(t *testing.T) {
	_, f := newStackWorld(t)
	for _, d := range []string{".git", "other-stack"} {
		if err := os.MkdirAll(filepath.Join(f.root, d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	f.bound = true
	if err := runStackStep(Command{Argv: []string{stepStackRelease}, Builtin: true}); err != nil || !f.bound {
		t.Fatalf("err %v, bound %v", err, f.bound)
	}
	if _, err := os.Lstat(filepath.Join(f.root, "other-stack")); err != nil {
		t.Fatal("the stack of someone else is gone")
	}
}

func TestStackInstallKeepsASourceItDidNotMake(t *testing.T) {
	w, f := newStackWorld(t)
	f.failCommit = true
	for _, d := range []string{".git"} {
		if err := os.MkdirAll(filepath.Join(f.root, d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	f.bound = true
	if res, err := w.apply(ActionRecipeInstall, demoStack); err != nil || res.Entry.Result != ResultRestored {
		t.Fatalf("result %v %+v", err, res.Entry)
	}
	if _, err := os.Lstat(filepath.Join(f.root, ".git")); err != nil || !f.bound {
		t.Fatalf("the source that was there is gone: %v bound %v", err, f.bound)
	}
}
