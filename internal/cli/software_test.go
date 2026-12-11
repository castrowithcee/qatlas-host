package cli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// useSoftwareEnv gives the commands the test recipe for the package demo-pkg, a dpkg that knows the packages
// in installed and the given state, so no real host is read.
func useSoftwareEnv(t *testing.T, installed map[string]string, st recipe.State) {
	t.Helper()
	old := softwareEnv
	t.Cleanup(func() { softwareEnv = old })
	reg, err := recipes.NewRegistry("demo-pkg")
	if err != nil {
		t.Fatal(err)
	}
	env := pkgmgr.Env{
		FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\n")}},
		Run: func(_ context.Context, _ string, args ...string) ([]byte, error) {
			if v, ok := installed[args[len(args)-1]]; ok {
				return []byte("install ok installed\t" + v), nil
			}
			return nil, errors.New("dpkg-query: no packages found matching " + args[len(args)-1])
		},
		Now: time.Now,
	}
	cols, err := recipe.NewCollections(reg, recipes.WebHost())
	if err != nil {
		t.Fatal(err)
	}
	softwareEnv = softwareEnvironment{recipes: func() *recipe.Registry { return reg }, collections: func() *recipe.Collections { return cols }, pkg: func() pkgmgr.Env { return env },
		readState: func() (recipe.State, error) { return st, nil }}
}

func TestSoftwareListShowsStatusReadOnly(t *testing.T) {
	useHostFixture(t, 0)
	useSoftwareEnv(t, nil, recipe.NewState())
	code, out, errOut := run(t, "software", "list", "--output", "table")
	if code != 0 || errOut != "" || !strings.Contains(out, "test-tool") || !strings.Contains(out, "missing") {
		t.Fatalf("code %d, out %q, stderr %q", code, out, errOut)
	}
	useSoftwareEnv(t, map[string]string{"demo-pkg": "1.0"}, recipe.NewState())
	if _, out, _ := run(t, "software", "list", "--output", "table"); !strings.Contains(out, "foreign") || !strings.Contains(out, "demo-pkg 1.0") {
		t.Errorf("a package without an entry is foreign:\n%s", out)
	}
}

func TestSoftwareShowNeverShowsASecretAndRefusesUnknownRecipes(t *testing.T) {
	useHostFixture(t, 0)
	st := recipe.NewState().With("test-tool", &recipe.Entry{Origin: recipe.OriginTakenOver, Settings: map[string]string{"mode": "loud"}})
	useSoftwareEnv(t, map[string]string{"demo-pkg": "1.0"}, st)
	code, out, _ := run(t, "software", "show", "test-tool", "--output", "table")
	if code != 0 || !strings.Contains(out, "taken-over") || !strings.Contains(out, "mode (choice): loud") || !strings.Contains(out, "token (masked): secret, kept in the vault") {
		t.Fatalf("code %d, out:\n%s", code, out)
	}
	if code, _, errOut := run(t, "software", "show", "nope"); code == 0 || !strings.Contains(errOut, "test-tool") {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
}

func TestSoftwareInstallShowsThePlanAndRefusesASecretArgument(t *testing.T) {
	f := newChangeFixture(t, 0)
	useSoftwareEnv(t, nil, recipe.NewState())
	reg := hostchange.NewRegistry()
	if err := hostchange.RegisterRecipeActions(reg, hostchange.RecipeHost{Env: softwareEnv.pkg(), Services: hostservices.Reader{}, Recipes: softwareEnv.recipes()}); err != nil {
		t.Fatal(err)
	}
	changeEnv.registry = func() *hostchange.Registry { return reg }
	code, _, errOut := run(t, "software", "install", "test-tool", "mode=loud")
	if code != 2 || !strings.Contains(errOut, "Install Test tool.") || !strings.Contains(errOut, "These commands run as root:") {
		t.Fatalf("code %d, stderr:\n%s", code, errOut)
	}
	code, _, errOut = run(t, "software", "install", "test-tool", "token=x", "--confirm")
	if code == 0 || !strings.Contains(errOut, "secret") || strings.Contains(errOut, "token=x") {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
	if len(f.w.calls) != 0 || len(f.audited) != 0 {
		t.Errorf("nothing may run: %v %v", f.w.calls, f.audited)
	}
}

func TestSoftwareChangesNeedRoot(t *testing.T) {
	newChangeFixture(t, 1000)
	useSoftwareEnv(t, nil, recipe.NewState())
	if code, _, errOut := run(t, "software", "remove", "test-tool", "--confirm"); code == 0 || !strings.Contains(errOut, "must run as root") {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
}

// useRecipeActions makes the recipe actions of the test recipe the actions of the change commands.
func useRecipeActions(t *testing.T) *changeFixture {
	t.Helper()
	f := newChangeFixture(t, 0)
	useSoftwareEnv(t, nil, recipe.NewState())
	reg := hostchange.NewRegistry()
	if err := hostchange.RegisterRecipeActions(reg, hostchange.RecipeHost{Env: softwareEnv.pkg(), Services: hostservices.Reader{}, Recipes: softwareEnv.recipes()}); err != nil {
		t.Fatal(err)
	}
	changeEnv.registry = func() *hostchange.Registry { return reg }
	// After the registry is built, which checks the recipe paths against the real write root.
	restore, err := hostchange.RedirectRecipeFilesForTest(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restore)
	return f
}

func TestSoftwareSecretsFromStdinReachTheHostServiceBeforeTheAction(t *testing.T) {
	f := useRecipeActions(t)
	var sent []json.RawMessage
	var ranBefore []int
	startFakeHostService(t, fakeHandlers{control.SoftwareSecretsSetCommand: func(raw json.RawMessage) any {
		sent = append(sent, raw)
		ranBefore = append(ranBefore, len(f.w.calls))
		return struct{}{}
	}})
	const value = "plain-x"
	body := `{"token":"` + value + `"}`
	// Without --confirm nothing is stored.
	code, out, errOut := runWithStdin(t, body, "software", "install", "test-tool", "--secrets-stdin")
	if code != 2 || len(sent) != 0 || strings.Contains(out+errOut, value) {
		t.Fatalf("preview: code %d, sent %d, out %q, stderr %q", code, len(sent), out, errOut)
	}
	code, out, errOut = runWithStdin(t, body, "software", "install", "test-tool", "--secrets-stdin", "--confirm")
	if len(sent) != 1 || ranBefore[0] != 0 || len(f.w.calls) == 0 {
		t.Fatalf("code %d: sent %d, commands before %v, after %d, stderr %q", code, len(sent), ranBefore, len(f.w.calls), errOut)
	}
	var a control.SoftwareSecretsSetArgs
	if err := json.Unmarshal(sent[0], &a); err != nil || a.Recipe != "test-tool" || a.Secrets["token"] != value {
		t.Fatalf("sent %s, %v", sent[0], err)
	}
	if strings.Contains(out+errOut, value) {
		t.Errorf("the secret is shown: %q %q", out, errOut)
	}
	for _, c := range f.w.calls {
		if strings.Contains(c, value) {
			t.Errorf("the secret is in a command: %q", c)
		}
	}
}

func TestSoftwareSecretsRefusedInputOrServiceStopsTheAction(t *testing.T) {
	f := useRecipeActions(t)
	var sent int
	startFakeHostService(t, fakeHandlers{control.SoftwareSecretsSetCommand: func(json.RawMessage) any {
		sent++
		return &control.Error{Code: control.CodeVaultLocked, Message: "the vault is locked"}
	}})
	for _, tc := range []struct{ stdin, want string }{
		{`{"mode":"loud"}`, "no secret setting"},
		{`{"token":"plain-x"}`, "locked"},
		{`not json`, "JSON object"},
		{`{"token":"plain-x"} {}`, "after the JSON object"},
	} {
		code, _, errOut := runWithStdin(t, tc.stdin, "software", "configure", "test-tool", "--secrets-stdin", "--confirm")
		if code == 0 || !strings.Contains(errOut, tc.want) || strings.Contains(errOut, "plain-x") {
			t.Errorf("%s: code %d, stderr %q", tc.stdin, code, errOut)
		}
	}
	useTerminalStdin(t, `{"token":"plain-x"}`)
	if code, _, errOut := run(t, "software", "configure", "test-tool", "--secrets-stdin", "--confirm"); code == 0 || !strings.Contains(errOut, "terminal") {
		t.Errorf("terminal: code %d, stderr %q", code, errOut)
	}
	if len(f.w.calls) != 0 || len(f.audited) != 0 || sent != 1 {
		t.Errorf("no action may run: %v %v, service asked %d times", f.w.calls, f.audited, sent)
	}
}
