package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// useOldFail2ban gives the commands a Rocky Linux host with the fail2ban of a release before the correction, as the state
// file of that release has it, and the actions of this build.
func useOldFail2ban(t *testing.T) *changeFixture {
	t.Helper()
	f := newChangeFixture(t, 0)
	const state = `{"format":1,"recipes":{"fail2ban":{"origin":"installed","settings":{"maxretry":"3"},"journal":["x"]}}}`
	st, err := recipe.ParseState([]byte(state))
	if err != nil {
		t.Fatal(err)
	}
	old := softwareEnv
	t.Cleanup(func() { softwareEnv = old })
	reg, cols := recipes.Default(), recipes.Collections()
	env := pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=rocky\nVERSION_ID=\"9.5\"\n")}},
		Run: func(context.Context, string, ...string) ([]byte, error) {
			return []byte("fail2ban-server 1.0-1\npython3-systemd 1.0-1\nnftables 1.0-1\n"), nil
		}, Now: time.Now}
	softwareEnv = softwareEnvironment{recipes: func() *recipe.Registry { return reg }, collections: func() *recipe.Collections { return cols },
		pkg: func() pkgmgr.Env { return env }, readState: func() (recipe.State, error) { return st, nil }}
	actions := hostchange.NewRegistry()
	if err := hostchange.RegisterRecipeActions(actions, hostchange.RecipeHost{Env: env, Services: hostservices.Reader{}, Recipes: reg}); err != nil {
		t.Fatal(err)
	}
	changeEnv.registry = func() *hostchange.Registry { return actions }
	dir := t.TempDir()
	restore, err := hostchange.RedirectRecipeFilesForTest(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restore)
	if err := os.WriteFile(filepath.Join(dir, "qhost-etc", "recipes.json"), []byte(state), 0o640); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestSoftwareListAndShowNameACorrection(t *testing.T) {
	useOldFail2ban(t)
	_, out, _ := run(t, "software", "list", "--output", "json")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) == 0 {
		t.Fatalf("%v %s", err, out)
	}
	for _, row := range rows {
		want := ""
		if row["name"] == "fail2ban" {
			want = "available"
		}
		if row["correction"] != want {
			t.Errorf("%v shows the correction %v, want %q", row["name"], row["correction"], want)
		}
	}
	_, out, _ = run(t, "software", "show", "fail2ban", "--output", "json")
	got := decode(t, out)
	changes, _ := got["correction_changes"].([]any)
	restarts, _ := got["correction_restarts"].([]any)
	if got["correction"] != "available" || len(changes) != 1 || !strings.Contains(changes[0].(string), "grep -P") || len(restarts) != 1 || restarts[0] != "fail2ban.service" {
		t.Errorf("%s", out)
	}
	if _, out, _ = run(t, "software", "list", "--output", "table"); !strings.Contains(out, "available") || strings.Contains(out, "grep -P") {
		t.Errorf("the table:\n%s", out)
	}
}

func TestSoftwareCorrectShowsWhatItDoesAndChangesNothingUnconfirmed(t *testing.T) {
	f := useOldFail2ban(t)
	code, out, errOut := run(t, "software", "correct", "fail2ban")
	if code != 2 || len(f.w.calls)+len(f.audited) != 0 {
		t.Fatalf("code %d calls %v\n%s", code, f.w.calls, errOut)
	}
	for _, want := range []string{"Apply the corrections of this release of qhost to fail2ban.", "grep -P", "Restart fail2ban.service", "maxretry=3", "/etc/fail2ban/action.d/qhost-nftables.conf"} {
		if !strings.Contains(out+errOut, want) {
			t.Errorf("the plan lacks %q:\n%s", want, errOut)
		}
	}
	if code, _, errOut := run(t, "software", "correct", "tmux"); code == 0 || !strings.Contains(errOut, "not led by qhost") {
		t.Errorf("code %d %s", code, errOut)
	}
}
