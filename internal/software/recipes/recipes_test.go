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

func TestWorkToolRecipes(t *testing.T) {
	reg := Default()
	for _, name := range []string{"fzf", "mc", "micro"} {
		rec, ok := reg.Get(name)
		if !ok {
			t.Fatalf("recipe %s is not registered", name)
		}
		if err := rec.Validate(); err != nil {
			t.Fatal(err)
		}
		if p := rec.Packages(); len(p) != 1 || p[0] != name {
			t.Fatalf("%s installs %v", name, p)
		}
	}
}
