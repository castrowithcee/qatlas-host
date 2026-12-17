package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/grants"
	"github.com/castrowithcee/qatlas-host/internal/registrylogin"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/stacksize"
)

const moveApp = "services:\n  app:\n    image: registry.example.test/demo/app:1.0\n"

// archEngine is a size engine that names the images of every stack and the platform of one of them.
type archEngine struct {
	noEngine
	refs []string
}

func (e archEngine) ImageRefs(context.Context, stacks.Stack) ([]string, error) { return e.refs, nil }
func (archEngine) ImageArch(_ context.Context, ref string) (string, error) {
	if strings.Contains(ref, "local") {
		return "linux/arm64", nil
	}
	return "", errors.New("no such image")
}

func withImages(t *testing.T, refs ...string) func(*service.Config) {
	t.Helper()
	store, err := stacksize.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := &stacksize.Measurer{Engine: archEngine{refs: refs}, BackupDir: t.TempDir()}
	svc := stacksize.New(m, store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return func(c *service.Config) { c.Sizes = svc }
}

// moveHarness binds a committed local folder of the stacks in files and waits until web is listed.
func moveHarness(t *testing.T, files map[string]string, opts ...func(*service.Config)) (*harness, string) {
	t.Helper()
	h := realGitService(t, opts...)
	dir := localRepo(t, files)
	if _, err := h.sourceAdd(dir); err != nil {
		t.Fatal(err)
	}
	h.waitStatus("stack listed", func(st control.StatusResult) bool { return len(stacksNamed(st, "web")) == 1 })
	return h, dir
}

func moveCheck(t *testing.T, h *harness, stack string) control.StackMoveCheckResult {
	t.Helper()
	var res control.StackMoveCheckResult
	if err := h.call(control.StackMoveCheckCommand, control.StackMoveCheckArgs{Stack: stack}, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func moveIssue(list []control.StackMoveIssue, code string) *control.StackMoveIssue {
	i := slices.IndexFunc(list, func(x control.StackMoveIssue) bool { return x.Code == code })
	if i < 0 {
		return nil
	}
	return &list[i]
}

func TestMoveCheckOfAPlainStackBlocksNothing(t *testing.T) {
	h, _ := moveHarness(t, map[string]string{"web/compose.yaml": moveApp})
	res := moveCheck(t, h, "web")
	if len(res.Blocks) != 0 || len(res.Warnings) != 0 || !res.CanExport() || !res.CanImportIntoExisting() || res.Engine != control.EngineSystem {
		t.Fatalf("res = %+v", res)
	}
	if !slices.ContainsFunc(res.NotChecked, func(n control.StackMoveUnchecked) bool { return n.What == "images" }) {
		t.Fatalf("images are not named as not checked: %+v", res.NotChecked)
	}
}

func TestMoveCheckBlocksABindMountOutsideTheFolder(t *testing.T) {
	compose := moveApp + "    volumes:\n      - ./data:/data\n      - /srv/other:/o\n      - ../shared:/s\n      - ~/x:/x\n"
	h, _ := moveHarness(t, map[string]string{"web/compose.yaml": compose})
	res := moveCheck(t, h, "web")
	b := moveIssue(res.Blocks, control.StackMoveOutsideBind)
	if b == nil || len(b.Items) != 3 || b.Condition != "" || res.CanExport() || b.Fix == "" || b.Reason == "" {
		t.Fatalf("block = %+v, res %+v", b, res)
	}
	if !slices.Contains(b.Items, "app: /srv/other") || !slices.Contains(b.Items, "app: ~/x") {
		t.Fatalf("items = %v", b.Items)
	}
}

func TestMoveCheckBlocksUncommittedChanges(t *testing.T) {
	h, dir := moveHarness(t, map[string]string{"web/compose.yaml": moveApp, "other/compose.yaml": moveApp})
	writeTree(t, dir, map[string]string{"web/notes.txt": "n\n", "other/notes.txt": "n\n"})
	res := moveCheck(t, h, "web")
	b := moveIssue(res.Blocks, control.StackMoveUncommitted)
	if b == nil || !slices.Equal(b.Items, []string{"web/notes.txt"}) || res.CanExport() {
		t.Fatalf("block = %+v", b)
	}
}

func TestMoveCheckBlocksAnUnreadableStack(t *testing.T) {
	h, _ := moveHarness(t, map[string]string{"web/compose.yaml": "services: [unclosed\n"})
	res := moveCheck(t, h, "web")
	if moveIssue(res.Blocks, control.StackMoveUnreadable) == nil || res.CanExport() || len(res.Warnings) != 0 {
		t.Fatalf("res = %+v", res)
	}
}

func TestMoveCheckBlocksARecipeStack(t *testing.T) {
	old := recipe.StackRoot
	t.Cleanup(func() { recipe.StackRoot = old })
	h := realGitService(t)
	dir := localRepo(t, map[string]string{"web/compose.yaml": moveApp})
	recipe.StackRoot = dir
	if _, err := h.sourceAdd(dir); err != nil {
		t.Fatal(err)
	}
	h.waitStatus("stack listed", func(st control.StatusResult) bool { return len(stacksNamed(st, "web")) == 1 })
	if res := moveCheck(t, h, "web"); moveIssue(res.Blocks, control.StackMoveRecipe) == nil || res.CanExport() {
		t.Fatalf("res = %+v", res)
	}
}

func TestMoveCheckBlocksAStackOfARootlessEngine(t *testing.T) {
	h, _ := moveHarness(t, map[string]string{"web/compose.yaml": moveApp}, func(c *service.Config) { c.Engine = "rootless:alice" })
	res := moveCheck(t, h, "web")
	if moveIssue(res.Blocks, control.StackMoveNotSystem) == nil || res.Engine != "rootless:alice" || res.CanExport() {
		t.Fatalf("res = %+v", res)
	}
}

// A stack that is the whole folder of its source still exports; only the import into an existing source is blocked.
func TestMoveCheckRootStackBlocksOnlyTheImportIntoAnExistingSource(t *testing.T) {
	h := realGitService(t)
	dir := localRepo(t, map[string]string{"compose.yaml": moveApp})
	if _, err := h.sourceAdd(dir); err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(dir)
	h.waitStatus("stack listed", func(st control.StatusResult) bool { return len(stacksNamed(st, name)) == 1 })
	res := moveCheck(t, h, name)
	b := moveIssue(res.Blocks, control.StackMoveRootStack)
	if b == nil || b.Condition != control.StackMoveIntoExisting || !res.CanExport() || res.CanImportIntoExisting() {
		t.Fatalf("res = %+v", res)
	}
}

func TestMoveCheckBlocksWhileARunIsActive(t *testing.T) {
	d := &fakeDeployer{}
	h := bound(t, d)
	entered, release := d.hold()
	var dep control.DeployResult
	if err := h.call(control.DeployCommand, control.DeployArgs{Stack: "plain-stack"}, &dep); err != nil {
		t.Fatal(err)
	}
	<-entered
	res := moveCheck(t, h, "plain-stack")
	release()
	waitRun(t, h, dep.ID)
	if moveIssue(res.Blocks, control.StackMoveRunActive) == nil || res.CanExport() {
		t.Fatalf("res = %+v", res)
	}
}

func TestMoveCheckWarnsOfWhatStaysBehind(t *testing.T) {
	compose := moveApp + "    volumes:\n      - shared:/s\n      - /cache\n    networks: [edge]\nnetworks:\n  edge:\n    external: true\n    name: demo-edge\nvolumes:\n  shared:\n    external: true\n"
	files := map[string]string{
		"web/compose.yaml": compose, "stage/compose.yaml": moveApp,
		stacks.SettingsPath("web"):   "version: 2\nbackup:\n  database: stop\n",
		stacks.SettingsPath("stage"): "version: 2\nupdate:\n  promote_source: web\n",
	}
	h, _ := moveHarness(t, files, withImages(t, "registry.example.test/demo/app:1.0", "local/demo:2"))
	if err := os.MkdirAll(h.state, 0o755); err != nil {
		t.Fatal(err)
	}
	store, err := grants.Open(h.state)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Upsert(control.Grant{ID: "g-0123abcd", User: "example-admin", UID: 4100, Action: "stack.restart", Stack: "web", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	var set control.CredentialSetArgs
	set.Name, _ = registrylogin.Name("registry.example.test")
	set.Value = "demo-user:demo-token"
	if err := h.call(control.CredentialSetCommand, set, nil); err != nil {
		t.Fatal(err)
	}
	res := moveCheck(t, h, "web")
	want := map[string][]string{
		control.StackMoveExternalNetwork: {"demo-edge"}, control.StackMoveExternalVolume: {"shared"}, control.StackMoveAnonymousVolume: {"app"},
		control.StackMoveDumpWay: {control.DumpWayStop}, control.StackMoveGrants: {"example-admin: stack.restart"},
		control.StackMovePromoteSource: {"stage"}, control.StackMoveRegistryLogin: {"registry.example.test"},
	}
	for code, items := range want {
		if w := moveIssue(res.Warnings, code); w == nil || !slices.Equal(w.Items, items) || w.Fix == "" || w.Reason == "" {
			t.Errorf("warning %s = %+v, want items %v", code, w, items)
		}
	}
	if len(res.Blocks) != 0 || !res.CanExport() {
		t.Fatalf("blocks = %+v", res.Blocks)
	}
	wantImages := []control.StackMoveImage{{Image: "local/demo:2", Architecture: "linux/arm64"}, {Image: "registry.example.test/demo/app:1.0"}}
	if !slices.Equal(res.Images, wantImages) {
		t.Fatalf("images = %+v", res.Images)
	}
}

func TestMoveCheckNamesWhatItCouldNotReadAndShowsNoSecret(t *testing.T) {
	compose := moveApp + "    volumes:\n      - ${DATA_ROOT}/db:/db\n      - ${UNSET_DIR}/x:/x\n    environment:\n      TOKEN: ${API_TOKEN}\n"
	files := map[string]string{
		"web/compose.yaml": compose, "web/.env": "DATA_ROOT=/srv/leakcheck-path\nDB_PASSWORD=hunter2-secret\n", "web/secrets.env": "API_TOKEN=tok-secret-xyz\n",
	}
	h, _ := moveHarness(t, files, withImages(t, "registry.example.test/demo/app:1.0"))
	res := moveCheck(t, h, "web")
	b := moveIssue(res.Blocks, control.StackMoveOutsideBind)
	if b == nil || !slices.Equal(b.Items, []string{"app: ${DATA_ROOT}/db"}) {
		t.Fatalf("block = %+v", b)
	}
	if !slices.ContainsFunc(res.NotChecked, func(n control.StackMoveUnchecked) bool {
		return n.What == "unresolved-paths" && n.Blocker && strings.Contains(n.Reason, "$UNSET_DIR")
	}) {
		t.Fatalf("not checked = %+v", res.NotChecked)
	}
	if res.CanExport() || res.CanImportIntoExisting() {
		t.Fatalf("a part that may hide a block was not checked, yet res = %+v", res)
	}
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"leakcheck-path", "hunter2-secret", "tok-secret-xyz"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("the result holds %q: %s", secret, raw)
		}
	}
}

func TestMoveCheckRefusesAnUnknownOrInvalidStack(t *testing.T) {
	h, _ := moveHarness(t, map[string]string{"web/compose.yaml": moveApp})
	wantCode(t, h.call(control.StackMoveCheckCommand, control.StackMoveCheckArgs{Stack: "gone"}, nil), control.CodeNoSuchStack)
	wantCode(t, h.call(control.StackMoveCheckCommand, control.StackMoveCheckArgs{Stack: "../x"}, nil), control.CodeInvalid)
}

func TestMoveCheckBlocksFilesAndVolumesOutsideTheFolder(t *testing.T) {
	compose := moveApp + "    env_file: ../shared.env\n    volumes:\n      - data:/data\nvolumes:\n  data:\n    driver_opts:\n      type: nfs\n      o: password=hunter2-secret\n      device: \":/export\"\n"
	h, _ := moveHarness(t, map[string]string{"web/compose.yaml": compose})
	res := moveCheck(t, h, "web")
	f, v := moveIssue(res.Blocks, control.StackMoveOutsideFile), moveIssue(res.Blocks, control.StackMoveOutsideBind)
	if f == nil || len(f.Items) != 1 || !strings.HasPrefix(f.Items[0], "app: ") || !strings.HasSuffix(f.Items[0], "/shared.env") {
		t.Fatalf("file block = %+v", f)
	}
	if v == nil || !slices.Equal(v.Items, []string{"volume data: :/export"}) || res.CanExport() {
		t.Fatalf("volume block = %+v", v)
	}
	if raw, _ := json.Marshal(res); strings.Contains(string(raw), "hunter2") {
		t.Fatalf("an option is in the result: %s", raw)
	}
}

func TestMoveCheckDoesNotClaimExportWhenIncludeCannotBeRead(t *testing.T) {
	compose := "include:\n  - other.yaml\n" + moveApp
	h, _ := moveHarness(t, map[string]string{"web/compose.yaml": compose, "web/other.yaml": "services: {}\n"})
	res := moveCheck(t, h, "web")
	if res.CanExport() || res.CanImportIntoExisting() || !slices.ContainsFunc(res.NotChecked, func(n control.StackMoveUnchecked) bool {
		return n.What == "included-files" && n.Blocker && strings.Contains(n.Reason, "include other.yaml")
	}) {
		t.Fatalf("res = %+v", res)
	}
}

func TestMoveCheckWarnsOfAnAbsoluteBindInsideTheFolder(t *testing.T) {
	h, dir := moveHarness(t, map[string]string{"web/compose.yaml": moveApp})
	writeTree(t, dir, map[string]string{"web/compose.yaml": moveApp + "    volumes:\n      - " + dir + "/web/data:/data\n"})
	res := moveCheck(t, h, "web")
	w := moveIssue(res.Warnings, control.StackMoveAbsoluteBind)
	if w == nil || !slices.Equal(w.Items, []string{"app: " + dir + "/web/data"}) || moveIssue(res.Blocks, control.StackMoveOutsideBind) != nil {
		t.Fatalf("res = %+v", res)
	}
}

func TestMoveCheckWarnsOfEachSystemPath(t *testing.T) {
	compose := moveApp + "    volumes:\n      - /var/run/docker.sock:/var/run/docker.sock\n      - /etc/localtime:/etc/localtime:ro\n"
	h, _ := moveHarness(t, map[string]string{"web/compose.yaml": compose})
	res := moveCheck(t, h, "web")
	var items []string
	for _, w := range res.Warnings {
		if w.Code == control.StackMoveSystemPath {
			if w.Reason == "" || w.Fix == "" || len(w.Items) != 1 {
				t.Fatalf("warning = %+v", w)
			}
			items = append(items, w.Items...)
		}
	}
	if !slices.Equal(items, []string{"app: /etc/localtime", "app: /var/run/docker.sock"}) || moveIssue(res.Blocks, control.StackMoveOutsideBind) != nil {
		t.Fatalf("items = %v, res = %+v", items, res)
	}
}
