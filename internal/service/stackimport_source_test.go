package service_test

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

func intoArgs(source string) control.StackImportCheckArgs {
	return control.StackImportCheckArgs{Stack: "shop", Into: source, Folder: filepath.Join(source, "shop")}
}

// importSource is a service with a local source that has the stack other and the files.
func importSource(t *testing.T, files map[string]string) (*harness, string) {
	t.Helper()
	h := realGitService(t, func(c *service.Config) { c.Deployer = &importDeployer{} })
	tree := map[string]string{"other/compose.yaml": moveCompose, "other/.env": "WEB_VERSION=1.2.3\n"}
	for k, v := range files {
		tree[k] = v
	}
	if tree["compose.yaml"] != "" {
		delete(tree, "other/compose.yaml")
		delete(tree, "other/.env")
	}
	dir := localRepo(t, tree)
	if _, err := h.sourceAdd(dir); err != nil {
		t.Fatal(err)
	}
	return h, dir
}

func TestImportCheckOfASourceHasTheBlocksOfAMove(t *testing.T) {
	for name, tc := range map[string]struct {
		files   map[string]string
		prepare func(dir string)
		codes   []string
	}{
		"a free place":         {nil, nil, nil},
		"a root stack":         {map[string]string{"compose.yaml": moveCompose, ".env": "WEB_VERSION=1\n"}, nil, []string{control.MoveRootStack}},
		"the folder is there":  {map[string]string{"shop/notes.txt": "x"}, nil, []string{control.MoveTargetExists}},
		"the name is taken":    {map[string]string{"store/compose.yaml": "name: shop\n" + moveCompose, "store/.env": "WEB_VERSION=1\n"}, nil, []string{control.StackImportNameTaken}},
		"settings are there":   {map[string]string{".qatlas/qhost/shop.yaml": "version: 2\n"}, nil, []string{control.StackImportSettings}},
		"the stack is ignored": {map[string]string{".gitignore": "/*\n!/other\n"}, nil, []string{control.StackImportIgnored}},
		"a merge is open":      {nil, func(dir string) { writeTree(t, dir, map[string]string{".git/MERGE_HEAD": headOf(t, dir) + "\n"}) }, []string{control.StackImportSource}},
	} {
		t.Run(name, func(t *testing.T) {
			h, dir := importSource(t, tc.files)
			if tc.prepare != nil {
				tc.prepare(dir)
			}
			before := gitOutput(t, dir, "status", "--porcelain")
			res, codes := importCheckOf(t, h, intoArgs(dir))
			if !slices.Equal(codes, tc.codes) || res.Into == nil || res.Into.Path != dir || res.Into.ID == "" || res.Into.Remote {
				t.Errorf("conflicts %+v, into %+v", res.Conflicts, res.Into)
			}
			if gitOutput(t, dir, "status", "--porcelain") != before {
				t.Error("the check changed the source")
			}
		})
	}
}

func TestImportCheckOfASourceRefusesOtherFolders(t *testing.T) {
	h, dir := importSource(t, nil)
	wantCode(t, h.call(control.StackImportCheckCommand, intoArgs(filepath.Join(dir, "other")), nil), control.CodeNoSuchSource)
	a := intoArgs(dir)
	a.Folder = filepath.Join(dir, "store")
	wantCode(t, h.call(control.StackImportCheckCommand, a, nil), control.CodeInvalid)
	wantCode(t, h.call(control.StackImportCommitCommand, control.StackImportCommitArgs{Stack: "shop", Source: dir}, nil), control.CodeInvalid)
	wantCode(t, h.call(control.StackImportCommitCommand, control.StackImportCommitArgs{Stack: "shop", Source: "/srv/none"}, nil), control.CodeNoSuchSource)
}

func TestImportCheckSaysThatASourceWithARemoteTakesNoSecretInEnv(t *testing.T) {
	h, dir := importSource(t, nil)
	a := intoArgs(dir)
	a.SecretKeys = []string{"API_PASSWORD"}
	res, codes := importCheckOf(t, h, a)
	if len(codes) != 0 || len(res.Warnings) != 1 || res.Warnings[0].Code != control.MoveSecretsInEnv || !slices.Equal(res.Warnings[0].Items, a.SecretKeys) {
		t.Errorf("a local source: %+v", res)
	}

	remote := startWith(t, nil, withDocker(&fakeDocker{}), func(c *service.Config) { c.Deployer = &importDeployer{} })
	remote.withKey()
	if _, err := remote.set(remote.srv.Key().Fingerprint); err != nil {
		t.Fatal(err)
	}
	a = intoArgs(remote.dir)
	a.SecretKeys = []string{"API_PASSWORD"}
	res, codes = importCheckOf(t, remote, a)
	// The fake repository ignores every file, which is one more conflict.
	if !slices.Contains(codes, control.MoveSecretsInEnv) || len(res.Warnings) != 0 || !res.Into.Remote || res.Into.URL == "" || !strings.Contains(res.Conflicts[0].Fix, "old host") {
		t.Errorf("a source with a remote: %+v, %+v", res, res.Into)
	}
}

func TestImportCheckNamesASourceThatDoesNotFollowItsRemote(t *testing.T) {
	h := startWith(t, nil, withDocker(&fakeDocker{}), func(c *service.Config) { c.Deployer = &importDeployer{} })
	h.withKey()
	h.git.SetFetchErr(errors.New("no route"))
	if _, err := h.set(h.srv.Key().Fingerprint); err != nil {
		t.Fatal(err)
	}
	h.waitStatus("the poll to fail", func(st control.StatusResult) bool { return st.Engine.PollError != "" })
	if res, codes := importCheckOf(t, h, intoArgs(h.dir)); !slices.Contains(codes, control.StackImportSource) || !strings.Contains(res.Conflicts[0].Reason, "brought up to date") {
		t.Errorf("conflicts = %+v", res.Conflicts)
	}
}
