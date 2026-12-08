package recipes

import "testing"

func TestProductionHasNoTestRecipe(t *testing.T) {
	if testPackage != "" {
		t.Fatal("the test package is set in a normal build")
	}
	if _, ok := Default().Get(TestRecipeName); ok {
		t.Fatal("the test recipe is registered without the build setting")
	}
}

func TestTestRecipeIsValidAndUsableWhenAsked(t *testing.T) {
	reg, err := NewRegistry("demo-package")
	if err != nil {
		t.Fatal(err)
	}
	rec, ok := reg.Get(TestRecipeName)
	if !ok || rec.Packages()[0] != "demo-package" {
		t.Fatal("the test recipe is missing")
	}
	files, err := rec.Files("apt", map[string]string{"greeting": "hi", "mode": "loud"})
	if err != nil || len(files) != 1 || string(files[0].Content) != "# Written by qhost.\ngreeting = hi\nmode = loud\n" {
		t.Fatalf("%v %v", files, err)
	}
}

func TestBackupToolRecipes(t *testing.T) {
	reg := Default()
	for name, pkg := range map[string]string{"restic": "restic", "borg": "borgbackup"} {
		rec, ok := reg.Get(name)
		if !ok || len(rec.Packages()) != 1 || rec.Packages()[0] != pkg || rec.MinVersions[pkg] == "" || len(rec.Settings) != 0 || rec.InstallableOn("dnf") || !rec.InstallableOn("apt") {
			t.Errorf("recipe %s is wrong: %+v", name, rec)
		}
	}
}
