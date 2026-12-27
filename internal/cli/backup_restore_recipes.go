package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
)

// restoreRecipes reads the recipes of a snapshot; tests replace it.
var restoreRecipes = hostchange.CheckRestoreRecipes

const backupRestoreRecipesLong = "restore-recipes brings the software recipes of the old server back from a snapshot. It reads recipes.json and\n" +
	"the daemon.json of Docker in the snapshot and lists every entry. state says whether an entry is new here,\n" +
	"present or unusable; selected says whether the step takes it over; reason says why not and what to do instead.\n\n" +
	"After your yes it runs the action backup.restore-recipes as root: it installs Docker first, then gives it the\n" +
	"old /etc/docker/daemon.json and restarts it, then installs the other recipes with their old settings, and\n" +
	"reports each entry as applied, present or skipped with the reason. --confirm skips the question; where nobody can\n" +
	"answer, it changes nothing (exit code 2). A recipe that fails does not hold back the others, and each installed one has its own\n" +
	"journal entry.\n\n" +
	"What is here is never replaced: a recipe that qhost leads or that was installed by hand, and a daemon.json that\n" +
	"is here (on the RHEL family a file with selinux-enabled alone gets the rest and keeps that value; else the old\n" +
	"value is left out). A data-root in the old file moves images, containers and volumes there; detail shows it. The\n" +
	"file is taken back when Docker does not start with it, and it is not set when Docker already holds containers or\n" +
	"volumes or when it opens the Docker API over TCP without tlsverify. Secrets of settings are not in the backup.\n" +
	"WireGuard and NetBird are named with the next step instead.\n\n" +
	"--skip and --add take the id of an entry and can be repeated. A second run changes nothing twice. The\n" +
	"snapshot counts as foreign input; an agent cannot run this command."

func newBackupRestoreRecipesCommand(program *cobracli.Program) *cobra.Command {
	return newRestoreStepCommand(program, "restore-recipes", "Install the recipes of the old server and its Docker settings from a snapshot (needs root)",
		backupRestoreRecipesLong, hostchange.ActionBackupRestoreRecipes, recipeStep)
}

func recipeStep(ctx context.Context, target, snapshot string) ([]hostrestore.Entry, error) {
	rec, err := compareRecord(ctx, target, snapshot)
	if err != nil {
		return nil, err
	}
	old, err := hostrestore.Description(rec)
	if err != nil {
		return nil, err
	}
	return hostrestore.Recipes(ctx, old, func(ctx context.Context) (hostchange.RecipeChecks, error) {
		return restoreRecipes(ctx, target, snapshot)
	})
}
