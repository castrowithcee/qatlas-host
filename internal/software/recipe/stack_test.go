package recipe

import (
	"context"
	"testing"
	"testing/fstest"
)

func container() Recipe {
	return Recipe{
		Name:      "demo-box",
		Title:     Text{EN: "Demo", DE: "Demo"},
		Summary:   Text{EN: "Demo.", DE: "Demo."},
		Steps:     []Step{Stack{Files: []StackFile{{Name: "compose.yaml", Template: "c"}, {Name: "box.env", Template: "e"}}}},
		Templates: fstest.MapFS{"c": {Data: []byte("name: demo-box\n")}, "e": {Data: []byte("X=1\n")}},
	}
}

func TestContainerRecipeValidatesAndRendersIntoItsStackFolder(t *testing.T) {
	r := container()
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	files, err := r.Files("apt", nil)
	if err != nil || len(files) != 2 || files[0].Path != "/srv/qhost/stacks/demo-box/compose.yaml" || string(files[1].Content) != "X=1\n" {
		t.Fatalf("files %+v %v", files, err)
	}
}

func TestContainerRecipeRefusesBadStacks(t *testing.T) {
	for name, edit := range map[string]func(*Recipe){
		"no compose file": func(r *Recipe) { r.Steps = []Step{Stack{Files: []StackFile{{Name: "box.env", Template: "e"}}}} },
		"path as name": func(r *Recipe) {
			r.Steps = []Step{Stack{Files: []StackFile{{Name: "compose.yaml", Template: "c"}, {Name: "a/b", Template: "e"}}}}
		},
		"hidden name": func(r *Recipe) {
			r.Steps = []Step{Stack{Files: []StackFile{{Name: "compose.yaml", Template: "c"}, {Name: ".git", Template: "e"}}}}
		},
		"name twice": func(r *Recipe) {
			r.Steps = []Step{Stack{Files: []StackFile{{Name: "compose.yaml", Template: "c"}, {Name: "compose.yaml", Template: "e"}}}}
		},
		"with a package":   func(r *Recipe) { r.Steps = append(r.Steps, Package{Names: []string{"demo-box"}}) },
		"with a file":      func(r *Recipe) { r.Steps = append(r.Steps, File{Path: "/etc/demo.conf", Template: "e"}) },
		"two stacks":       func(r *Recipe) { r.Steps = append(r.Steps, r.Steps[0]) },
		"template missing": func(r *Recipe) { r.Templates = fstest.MapFS{"c": {Data: []byte("x")}} },
	} {
		r := container()
		edit(&r)
		if err := r.Validate(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestDetectOfAContainerRecipeReadsTheStateOnly(t *testing.T) {
	r := container()
	for name, tc := range map[string]struct {
		state State
		want  Status
	}{
		"missing":   {NewState(), Missing},
		"installed": {NewState().With("demo-box", &Entry{Origin: OriginInstalled}), Installed},
	} {
		// the reader has no package, so any read of packages would show
		if d, err := Detect(context.Background(), fakeReader(nil), r, tc.state); err != nil || d.Status != tc.want {
			t.Errorf("%s: %+v %v", name, d, err)
		}
	}
}
