package recipes

import (
	"strings"
	"testing"
)

func TestArgusTakesTheReleaseOfItsRepositoryForOneUser(t *testing.T) {
	rec, _ := Default().Get(ArgusRecipeName)
	rel, ok := rec.Release()
	if !ok || rel.Repository != "castrowithcee/qatlas-argus" || rel.Namespace != "qargus-release" || len(rel.Keys) != 1 || rel.UserSetting != "user" {
		t.Fatalf("%+v", rel)
	}
	for user, good := range map[string]bool{"": true, "ada": true, "test_user-1": true, "root": false, "Ada": false, "a b": false, "../x": false, "-x": false} {
		if _, err := rec.Check(map[string]string{"user": user}); (err == nil) != good {
			t.Errorf("%q: %v", user, err)
		}
	}
	if install, configure := Elsewhere(ArgusRecipeName); !install || configure {
		t.Errorf("elsewhere: install %v, configure %v", install, configure)
	}
	old := extraArgusKey
	t.Cleanup(func() { extraArgusKey = old })
	extraArgusKey = strings.Replace(argusKeys[0], "AAAAID7C", "AAAAID7D", 1)
	rec = argusRecipe()
	if rel, _ := rec.Release(); len(rel.Keys) != 2 || len(argusKeys) != 1 || rec.Validate() != nil {
		t.Errorf("%v, %v", rel.Keys, rec.Validate())
	}
}
