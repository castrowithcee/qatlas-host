package stacks

import (
	"os"
	"os/user"
	"testing"
)

func TestSecretsRewriteKeepsOnlyAGroupThatHasAName(t *testing.T) {
	old := lookupGroupID
	t.Cleanup(func() { lookupGroupID = old })
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"known", nil, true},
		{"removed account", user.UnknownGroupIdError("996"), false},
		{"lookup failed otherwise", os.ErrPermission, true},
	} {
		lookupGroupID = func(string) (*user.Group, error) { return &user.Group{}, tc.err }
		if got := groupExists(996); got != tc.want {
			t.Errorf("%s: groupExists = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestSecretsRewriteWithAnOrphanGroupKeepsTheModeAndWritesTheFile(t *testing.T) {
	old := lookupGroupID
	t.Cleanup(func() { lookupGroupID = old })
	lookupGroupID = func(id string) (*user.Group, error) { return nil, user.UnknownGroupIdError(id) }
	st := secretStack(t, nil)
	if err := os.WriteFile(st.Dir+"/"+SecretsFile, []byte("A_KEY=old-value-not-real\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := writeSecretLines(st, []string{"A_KEY=new-value-not-real"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(st.Dir + "/" + SecretsFile)
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("%v %v", info, err)
	}
}
