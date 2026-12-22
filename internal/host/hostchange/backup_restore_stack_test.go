package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeRestore stands in for the deploy service of the system engine and records what it was asked.
type fakeRestore struct {
	parts             StackParts
	loadErr, startErr error
	created           []StackVolume
	calls             []string
}

// stackAt names the stack with its engine, when it is not the system engine.
func stackAt(engine, stack string) string {
	if engine == "" {
		return stack
	}
	return stack + "@" + engine
}

func (f *fakeRestore) Parts(context.Context, string, string) (StackParts, error) { return f.parts, nil }
func (f *fakeRestore) Stop(_ context.Context, engine, stack string) error {
	f.calls = append(f.calls, "stop "+stackAt(engine, stack))
	return nil
}
func (f *fakeRestore) Start(_ context.Context, engine, stack string) error {
	f.calls = append(f.calls, "start "+stackAt(engine, stack))
	return f.startErr
}
func (f *fakeRestore) Create(_ context.Context, engine, stack string) ([]StackVolume, error) {
	f.calls = append(f.calls, "create "+stackAt(engine, stack))
	return f.created, nil
}
func (f *fakeRestore) FirstRun(_ context.Context, engine, stack string) error {
	f.calls = append(f.calls, "first-run "+stackAt(engine, stack))
	return f.startErr
}
func (f *fakeRestore) LoadDump(_ context.Context, engine, stack, service string) error {
	f.calls = append(f.calls, "load "+stackAt(engine, stack)+" "+service)
	return f.loadErr
}

func useFakeRestore(t *testing.T) *fakeRestore {
	t.Helper()
	old, f := stackRestore, &fakeRestore{}
	stackRestore = f
	t.Cleanup(func() { stackRestore = old })
	return f
}

var shopParts = StackParts{Way: wayDump, Folders: []string{"/srv/stacks/shop/data"},
	Volumes: []StackVolume{{Name: "demo-shop_db", Mountpoint: dockerVolumes + "/demo-shop_db/_data"}},
	Dumps:   []StackDump{{Service: "db", Kind: "postgresql", File: "db.sql"}}}

func shopArgs(t *testing.T) []string {
	t.Helper()
	parts, err := RestoreStackParts(shopParts)
	if err != nil {
		t.Fatal(err)
	}
	return append([]string{"disk", "0123abcd", "shop"}, parts...)
}

const shopDump = "/var/lib/qhost-deploy/dumps/shop/db.sql"

// checkStackOrder holds the order of the restore of a stack: extract, look for each part, stage the dump, stop, replace
// the data, load the dump, start.
func checkStackOrder(t *testing.T, lines []string) {
	t.Helper()
	idx := func(prefix string) int {
		i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, prefix) })
		if i < 0 {
			t.Fatalf("no command starts with %q in\n%s", prefix, strings.Join(lines, "\n"))
		}
		return i
	}
	order := []int{idx("systemd-run"), idx("find " + RestoreStage + shopDump), idx("cp -- " + RestoreStage + shopDump + " /var/lib/qhost-deploy/restore/shop/db.sql"),
		idx(builtinPrefix + "stack-restore-stop shop"), idx(builtinPrefix + "stack-restore-data shop /srv/stacks/shop/data"),
		idx(builtinPrefix + "stack-restore-data shop " + dockerVolumes + "/demo-shop_db/_data"),
		idx(builtinPrefix + "stack-dump-load shop db"), idx(builtinPrefix + "stack-restore-start shop")}
	if !slices.IsSorted(order) {
		t.Errorf("order wrong:\n%s", strings.Join(lines, "\n"))
	}
}

func TestRestoreStackChecksEverythingBeforeTheStopAndLoadsTheDumpAfterTheData(t *testing.T) {
	restoreTargets(t)
	plan, err := planBackupRestoreStack(shopArgs(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	lines := displays(plan.Commands)
	checkStackOrder(t, lines)
	for _, p := range []string{"/srv/stacks/shop/data", dockerVolumes + "/demo-shop_db/_data", shopDump} {
		if !strings.Contains(lines[3], "--include "+p) || !slices.Contains(lines, "find "+RestoreStage+p+" -maxdepth 0") {
			t.Errorf("%s is not extracted and looked for:\n%s", p, strings.Join(lines, "\n"))
		}
	}
	if lines[len(lines)-1] != "rm -rf -- "+RestoreStage || lines[len(lines)-2] != "rm -rf -- /var/lib/qhost-deploy/restore/shop" {
		t.Errorf("the private folders are not cleared at the end:\n%s", strings.Join(lines, "\n"))
	}
	for _, want := range []string{"/srv/stacks/shop/data", "the volume demo-shop_db (" + dockerVolumes + "/demo-shop_db/_data)", "postgresql in db", "stays stopped"} {
		if !strings.Contains(plan.Sentence, want) {
			t.Errorf("the sentence does not name %q: %s", want, plan.Sentence)
		}
	}
	if plan.NotReversible == "" {
		t.Error("the restore claims it can be undone")
	}
}

func TestRestoreStackWithOnlyADumpLoadsItAndSaysTheAnonymousVolumesStay(t *testing.T) {
	restoreTargets(t)
	parts, err := RestoreStackParts(StackParts{Way: wayDump, Dumps: []StackDump{{Service: "db", Kind: "postgresql", File: "db.sql"}}, Anonymous: true})
	if err != nil || !slices.Equal(parts, []string{"way=dump", "dump=postgresql/db/db.sql", "anonymous=yes"}) {
		t.Fatalf("parts %q, %v", parts, err)
	}
	plan, err := planBackupRestoreStack(append([]string{"disk", "0123abcd", "shop"}, parts...), nil)
	if err != nil {
		t.Fatal(err)
	}
	lines := displays(plan.Commands)
	all := strings.Join(lines, "\n")
	idx := func(prefix string) int {
		return slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, prefix) })
	}
	order := []int{idx("systemd-run"), idx("find " + RestoreStage + shopDump), idx("cp -- " + RestoreStage + shopDump),
		idx(builtinPrefix + "stack-restore-stop shop"), idx(builtinPrefix + "stack-dump-load shop db"), idx(builtinPrefix + "stack-restore-start shop")}
	if slices.Contains(order, -1) || !slices.IsSorted(order) || strings.Contains(all, "stack-restore-data") || !strings.Contains(lines[3], "--include "+shopDump) {
		t.Errorf("commands:\n%s", all)
	}
	for _, want := range []string{"restores the dumps of its databases into", "postgresql in db", "anonymous volumes", "they are not restored"} {
		if !strings.Contains(plan.Sentence, want) {
			t.Errorf("the sentence does not say %q: %s", want, plan.Sentence)
		}
	}
	if strings.Contains(plan.Sentence, "empties") {
		t.Errorf("the sentence names folders to empty: %s", plan.Sentence)
	}
}

func TestRestoreStackWithoutADumpSaysWhyAndLoadsNothing(t *testing.T) {
	restoreTargets(t)
	for way, want := range map[string]string{wayCommand: "own command", wayStop: "stopped for its backup", wayFiles: "knows no database"} {
		plan, err := planBackupRestoreStack([]string{"disk", "0123abcd", "shop", "way=" + way, "volume=demo-shop_db"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(plan.Sentence, want) || strings.Contains(strings.Join(displays(plan.Commands), "\n"), "stack-dump-load") {
			t.Errorf("%s: %s", way, plan.Sentence)
		}
	}
}

func TestRestoreStackRefusesPartsThatAreNoDataOfAStack(t *testing.T) {
	restoreTargets(t)
	for name, parts := range map[string][]string{
		"no way":            {"folder=/srv/stacks/shop/data"},
		"unknown way":       {"way=guess", "folder=/srv/stacks/shop/data"},
		"nothing":           {"way=files"},
		"root":              {"way=files", "folder=/"},
		"below root":        {"way=files", "folder=/srv"},
		"relative":          {"way=files", "folder=srv/stacks/shop"},
		"dotdot":            {"way=files", "folder=/srv/stacks/../../etc"},
		"system":            {"way=files", "folder=/etc/shop"},
		"journal":           {"way=files", "folder=/var/lib/qhost-host/journal"},
		"volumes of docker": {"way=files", "folder=/var/lib/docker/volumes/x/_data"},
		"state of deploy":   {"way=files", "folder=/var/lib/qhost-deploy/dumps"},
		"above the state":   {"way=files", "folder=/var/lib"},
		"git":               {"way=files", "folder=/srv/stacks/shop/.git"},
		"volume option":     {"way=files", "volume=-v"},
		"volume path":       {"way=files", "volume=../x"},
		"twice":             {"way=files", "volume=a", "volume=a"},
		"dump without way":  {"way=files", "volume=a", "dump=postgresql/db/db.sql"},
		"dump without file": {"way=dump", "volume=a", "dump=postgresql/db"},
		"bad kind":          {"way=dump", "volume=a", "dump=Post-gres/db/db.sql"},
		"bad service":       {"way=dump", "volume=a", "dump=postgresql/../db/db.sql"},
		"hidden file":       {"way=dump", "volume=a", "dump=postgresql/db/.db.sql"},
		"service twice":     {"way=dump", "volume=a", "dump=postgresql/db/db.sql", "dump=redis/db/db.rdb"},
		"other part":        {"way=files", "file=/srv/x"},
		"anonymous only":    {"way=files", "anonymous=yes"},
		"anonymous no":      {"way=files", "volume=a", "anonymous=no"},
	} {
		if _, err := planBackupRestoreStack(append([]string{"disk", "0123abcd", "shop"}, parts...), nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := planBackupRestoreStack([]string{"disk", "0123abcd", "../shop", "way=files", "volume=a"}, nil); err == nil {
		t.Error("a stack name with a path was accepted")
	}
	elsewhere := shopParts
	elsewhere.Volumes = []StackVolume{{Name: "demo-shop_db", Mountpoint: "/mnt/elsewhere"}}
	if _, err := RestoreStackParts(elsewhere); err == nil {
		t.Error("a volume outside the folder of the volumes was accepted")
	}
}

func TestRestoreStackCaptureAsksTheServiceAgain(t *testing.T) {
	restoreTargets(t)
	f := useFakeRestore(t)
	plan, err := planBackupRestoreStack(shopArgs(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	f.parts = shopParts
	if _, err := plan.Capture(context.Background()); err != nil {
		t.Errorf("the same parts were refused: %v", err)
	}
	f.parts.Volumes = append(f.parts.Volumes, StackVolume{Name: "demo-shop_cache", Mountpoint: dockerVolumes + "/demo-shop_cache/_data"})
	if _, err := plan.Capture(context.Background()); err == nil {
		t.Error("parts the person did not see were accepted")
	}
}

func TestRestoreStackStepsLeaveTheStackStoppedWhenTheyFail(t *testing.T) {
	f := useFakeRestore(t)
	f.loadErr = errors.New("psql: connection refused")
	err := runStackRestoreStep(Command{Argv: []string{stepStackDumpLoad, "shop", "db"}, Builtin: true})
	if err == nil || !strings.Contains(err.Error(), "connection refused") || !strings.Contains(err.Error(), "stays stopped") {
		t.Errorf("load: %v", err)
	}
	f.startErr = errors.New("check failed")
	err = runStackRestoreStep(Command{Argv: []string{stepStackRestoreStart, "shop"}, Builtin: true})
	if err == nil || !strings.Contains(err.Error(), "stays stopped") {
		t.Errorf("start: %v", err)
	}
	missing := filepath.Join(t.TempDir(), "data")
	err = runStackRestoreStep(Command{Argv: []string{stepStackRestoreData, "shop", missing}, Builtin: true})
	if err == nil || !strings.Contains(err.Error(), "stays stopped") {
		t.Errorf("data: %v", err)
	}
	if want := []string{"load shop db", "stop shop", "start shop", "stop shop", "stop shop"}; !slices.Equal(f.calls, want) {
		t.Errorf("calls %q, want %q", f.calls, want)
	}
	if _, err := os.Lstat(missing); err == nil {
		t.Error("a folder was made for data the snapshot does not hold")
	}
	if err := runStackRestoreStep(Command{Argv: []string{stepStackDumpLoad, "shop", "../db"}, Builtin: true}); err == nil {
		t.Error("a bad service was taken")
	}
}

func TestReplaceStackDataMakesTheFolderEqualToTheSnapshot(t *testing.T) {
	dir := t.TempDir()
	src, dest := filepath.Join(dir, "stage", "data"), filepath.Join(dir, "data")
	write := func(p, content string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(src, "pg", "table"), "restored")
	write(filepath.Join(dest, "pg", "table"), "broken")
	write(filepath.Join(dest, "later"), "made after the snapshot")
	if err := replaceStackData(context.Background(), src, dest); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "pg", "table")); string(b) != "restored" {
		t.Errorf("table holds %q", b)
	}
	if _, err := os.Lstat(filepath.Join(dest, "later")); err == nil {
		t.Error("a file that is not in the snapshot stayed")
	}
	fresh := filepath.Join(dir, "new", "data")
	if err := replaceStackData(context.Background(), src, fresh); err != nil {
		t.Fatalf("a missing folder: %v", err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(dest, link); err != nil {
		t.Fatal(err)
	}
	if err := replaceStackData(context.Background(), src, link); err == nil {
		t.Error("a link was emptied")
	}
	if _, err := os.Lstat(filepath.Join(dest, "pg", "table")); err != nil {
		t.Errorf("the target of the link was touched: %v", err)
	}
}

func TestRestoreOfAStackThisHostLacksCreatesItBeforeTheDataAndEndsWithItsFirstRun(t *testing.T) {
	restoreTargets(t)
	p := StackParts{Way: wayDump, Folders: []string{"/srv/stacks/shop/data"}, Volumes: []StackVolume{{Name: "shop_db", Missing: true}},
		Dumps: []StackDump{{Service: "db", Kind: "postgresql", File: "db.sql"}}, Create: true, First: true}
	parts, err := RestoreStackParts(p)
	if want := []string{"way=dump", "folder=/srv/stacks/shop/data", "volume=shop_db", "dump=postgresql/db/db.sql"}; err != nil ||
		!slices.Equal(parts, []string{want[0], want[1], want[2], "new=shop_db", want[3], "create=yes", "first=yes"}) {
		t.Fatalf("parts %q, %v", parts, err)
	}
	plan, err := planBackupRestoreStack(append([]string{"disk", "0123abcd", "shop"}, parts...), nil)
	if err != nil {
		t.Fatal(err)
	}
	var steps []string
	for _, l := range displays(plan.Commands) {
		if s, ok := strings.CutPrefix(l, builtinPrefix); ok {
			steps = append(steps, s)
		}
	}
	if want := []string{"stack-restore-stop shop", "stack-restore-create shop shop_db", "stack-restore-data shop /srv/stacks/shop/data",
		"stack-restore-data shop " + volumeData("shop_db"), "stack-dump-load shop db", "stack-restore-first-run shop"}; !slices.Equal(steps, want) {
		t.Errorf("steps %q", steps)
	}
	for _, want := range []string{"without starting anything (new volumes: shop_db)", "never deployed here", "stays stopped"} {
		if !strings.Contains(plan.Sentence, want) {
			t.Errorf("the sentence does not say %q: %s", want, plan.Sentence)
		}
	}
	for name, bad := range map[string][]string{"new without volume": {"way=files", "folder=/srv/stacks/shop/data", "new=shop_db", "create=yes"},
		"new without create": {"way=files", "volume=shop_db", "new=shop_db"}, "create no": {"way=files", "volume=shop_db", "create=no"}} {
		if _, err := parseStackParts(bad); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestACreatedVolumeInAnotherPlaceLeavesTheStackStopped(t *testing.T) {
	f := useFakeRestore(t)
	step := Command{Argv: []string{stepStackRestoreCreate, "shop", "shop_db"}, Builtin: true}
	f.created = []StackVolume{{Name: "shop_db", Mountpoint: volumeData("shop_db")}}
	if err := runStackRestoreStep(step); err != nil || !slices.Equal(f.calls, []string{"create shop"}) {
		t.Fatalf("%v, %q", err, f.calls)
	}
	f.created, f.calls = []StackVolume{{Name: "shop_db", Mountpoint: "/mnt/docker/volumes/shop_db/_data"}}, nil
	if err := runStackRestoreStep(step); err == nil || !strings.Contains(err.Error(), "stays stopped") || !slices.Equal(f.calls, []string{"create shop", "stop shop"}) {
		t.Fatalf("%v, %q", err, f.calls)
	}
	f.startErr, f.calls = errors.New("rolled back"), nil
	if err := runStackRestoreStep(Command{Argv: []string{stepStackRestoreFirst, "shop"}, Builtin: true}); err == nil ||
		!slices.Equal(f.calls, []string{"first-run shop", "stop shop"}) {
		t.Fatalf("%v, %q", err, f.calls)
	}
}
