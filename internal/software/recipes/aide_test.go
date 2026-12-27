package recipes

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

func TestAideConfigurationKeepsItsOwnPathsAndQuotesTheFolders(t *testing.T) {
	rec := aideRecipe()
	for _, backend := range []string{"apt", "dnf"} {
		values, err := rec.Check(map[string]string{"include": "/srv/www /data/x.y", "exclude": "/opt/app+1"})
		if err != nil {
			t.Fatal(err)
		}
		files, err := rec.Files(backend, values)
		if err != nil || len(files) != 1 || files[0].Path != AideConfigPath {
			t.Fatalf("%v %v", files, err)
		}
		text := string(files[0].Content)
		for _, want := range []string{
			"database_in=file:" + AideDatabasePath + "\n", "database_out=file:" + AideNewDatabasePath + "\n",
			"\n/etc Files\n", `/srv/www(/.*)?$ Files`, `/data/x\.y(/.*)?$ Files`, `!/opt/app\+1(/.*)?$`,
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: %q is missing", backend, want)
			}
		}
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, "@@") {
				t.Errorf("a directive: %q", line)
			}
		}
	}
	values, err := rec.Check(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rec.Files("apt", values); err != nil {
		t.Fatalf("without folders: %v", err)
	}
}

func TestAideFoldersAreChecked(t *testing.T) {
	for _, v := range []string{"/srv", "/srv/www /opt/app_2", "/home/demo-user/.config"} {
		if err := validAideFolders(v); err != nil {
			t.Errorf("%q: %v", v, err)
		}
	}
	for _, v := range []string{
		"", "srv", "/", "/srv/", "/srv/../etc", "/srv/*", "/srv/a|b", "/srv/(a)", "/srv/a$", "!/etc", "=/etc", "@@x_include /tmp/x",
		"/srv/@@{HOSTNAME}", "/srv\n@@x_include /tmp/x", "/srv/a#", `/srv/a\b`, strings.Repeat("/a ", maxAideFolders+1),
	} {
		if validAideFolders(v) == nil {
			t.Errorf("%q was accepted", v)
		}
	}
}

func TestAideLeavesTheSetupOfThePackageAlone(t *testing.T) {
	for _, s := range aideRecipe().Steps {
		switch st := s.(type) {
		case recipe.File, recipe.Merge:
			t.Errorf("it writes a file of the tool: %+v", st)
		case recipe.OwnFile:
			if st.Path != AideConfigPath {
				t.Errorf("%s is not the file of qhost", st.Path)
			}
		}
	}
}
