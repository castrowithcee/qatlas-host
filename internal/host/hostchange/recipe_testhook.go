package hostchange

import (
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// RedirectRecipeFilesForTest points the recipe state file and the File step write root at a fresh tree below
// dir and returns the function that restores them. Only tests call it, so they never read the real /etc.
func RedirectRecipeFilesForTest(dir string) (restore func(), err error) {
	for _, d := range []string{"etc", "qhost-etc"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o750); err != nil {
			return nil, err
		}
	}
	oldRoot, oldState, oldVer := recipe.WriteRoot, recipeStatePath, recipeInstalledVersion
	recipe.WriteRoot, recipeStatePath = dir+"/etc/", dir+"/qhost-etc/recipes.json"
	recipeInstalledVersion = func(string) string { return "1.0-1" }
	return func() { recipe.WriteRoot, recipeStatePath, recipeInstalledVersion = oldRoot, oldState, oldVer }, nil
}
