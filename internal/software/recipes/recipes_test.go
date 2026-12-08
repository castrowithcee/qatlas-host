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
