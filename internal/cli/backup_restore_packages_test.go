package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/oldaccounts"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

func TestBackupRestorePackagesShowsTheEntriesAndChangesNothingUnconfirmed(t *testing.T) {
	useHostFixture(t, 0)
	data, _ := json.Marshal(hostdescription.Description{Format: 1,
		Software: hostdescription.Software{PackageManager: "apt", Packages: []string{"htop", "cloud-init"}}})
	useCompare(t, hostchange.SnapshotRecord{Description: data}, nil)
	old := restoreHere
	t.Cleanup(func() { restoreHere = old })
	restoreHere = func() pkgmgr.Env {
		return pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\n")}},
			Run: func(context.Context, string, ...string) ([]byte, error) { return nil, nil }}
	}
	code, stdout, _ := run(t, "backup", "restore-packages", "disk", "0123abcd", "--skip", "package:htop", "--output", "json")
	if code != 0 || !strings.Contains(stdout, "left out by you") || !strings.Contains(stdout, "belong to this server") {
		t.Errorf("nothing chosen: code %d, stdout %q", code, stdout)
	}
	if code, stdout, stderr := run(t, "backup", "restore-packages", "disk", "0123abcd", "--add", "package:cloud-init"); code != 2 {
		t.Errorf("adding what is never taken: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestBackupRestoreRecipesShowsTheDataRoot(t *testing.T) {
	useHostFixture(t, 0)
	data, _ := json.Marshal(hostdescription.Description{Format: 1,
		Software: hostdescription.Software{Recipes: []hostdescription.Recipe{{Name: "docker", Status: "installed"}, {Name: "restic", Status: "installed"}}}})
	useCompare(t, hostchange.SnapshotRecord{Description: data}, nil)
	old := restoreRecipes
	t.Cleanup(func() { restoreRecipes = old })
	restoreRecipes = func(context.Context, string, string) (hostchange.RecipeChecks, error) {
		return hostchange.RecipeChecks{Recipes: []hostchange.RecipeCheck{{Name: "docker"}},
			Docker: &hostchange.DockerConfigCheck{DataRoot: "/srv/docker", Keys: []string{"data-root"}}}, nil
	}
	code, stdout, _ := run(t, "backup", "restore-recipes", "disk", "0123abcd", "--output", "json")
	for _, want := range []string{"recipe:docker", "data-root /srv/docker", "recipe:restic", "holds no settings"} {
		if code != 2 || !strings.Contains(stdout, want) {
			t.Errorf("code %d, stdout lacks %q: %q", code, want, stdout)
		}
	}
}

func TestBackupRestoreAccountsShowsTheRights(t *testing.T) {
	useHostFixture(t, 0)
	old := restoreAccounts
	t.Cleanup(func() { restoreAccounts = old })
	restoreAccounts = func(context.Context, string, string) (hostchange.AccountChecks, error) {
		return hostchange.AccountChecks{Plan: oldaccounts.Plan{Accounts: []oldaccounts.AccountPlan{
			{Account: oldaccounts.Account{Name: "anna"}, Number: 1002, Rights: []string{"the group sudo"}}}},
			Keys: []hostchange.KeyCheck{{Name: "anna", Keys: []string{"ssh-ed25519 made-up"}}}}, nil
	}
	code, stdout, stderr := run(t, "backup", "restore-accounts", "disk", "0123abcd", "--output", "json")
	for _, want := range []string{"user:anna", "ADMINISTRATOR RIGHTS here through the group sudo", "keys:anna", "left out by default"} {
		if code != 2 || !strings.Contains(stdout, want) {
			t.Errorf("code %d, stdout lacks %q: %q", code, want, stdout)
		}
	}
	if strings.Contains(stderr, "keys:anna") {
		t.Errorf("the keys are taken without being asked for: %q", stderr)
	}
}
