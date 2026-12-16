package cli

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/castrowithcee/qatlas-host/internal/channeltest"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
	"github.com/castrowithcee/qatlas-host/internal/stackimport"
)

const importCompose = "services:\n  db:\n    image: postgres:16\n    privileged: true\n    volumes: [\"db:/var/lib/postgresql/data\", \"/var/run/docker.sock:/s\"]\n    ports: [\"5432:5432\"]\nvolumes:\n  db:\n"

// importFixture is an archive of the stack shop on a host with a deploy service that finds no conflict, and the action
// stack.import that only notes what it gets.
type importFixture struct {
	file, pass, folder string
	args               []string
	input              []byte
	handlers           fakeHandlers
}

func testArchive(t *testing.T, pass string) []byte {
	t.Helper()
	m, _ := json.Marshal(stackarchive.Manifest{Format: 1, Version: "1.2.3", Created: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), Stack: "shop", Project: "shop", Engine: "system",
		Architecture: "linux/amd64", Stopped: true, Versioned: []string{"compose.yaml", "README.md"}, Folders: []string{}, Volumes: []stackarchive.Volume{{Key: "db", Name: "shop_db"}},
		Dumps: []stackarchive.Dump{{Service: "db", Kind: "postgresql", File: "db.sql"}}, Routes: []stackarchive.Route{{Domain: "shop.example.test", Service: "db", Port: 5432, Cert: "acme"}},
		Ports: []stackarchive.Port{{Service: "db", Port: 5432, Open: true, Reason: "demo shop"}}})
	to, err := age.NewScryptRecipient(pass)
	if err != nil {
		t.Fatal(err)
	}
	to.SetWorkFactor(10)
	var out bytes.Buffer
	enc, err := age.Encrypt(&out, to)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(enc)
	for _, e := range [][2]string{{"manifest.json", string(m)}, {"stack/", ""}, {"stack/compose.yaml", importCompose}, {"volumes/db/", ""}, {"volumes/db/f", "v"}, {"dumps/db.sql", "select 1;"}} {
		h := &tar.Header{Name: e[0], Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(e[1]))}
		if strings.HasSuffix(e[0], "/") {
			h.Typeflag, h.Mode = tar.TypeDir, 0o755
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(e[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(tw.Close(), enc.Close()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func newImportFixture(t *testing.T) *importFixture {
	t.Helper()
	useRegularBackupActions(t)
	useFolderHost(t)
	useEndpoint(t, channeltest.Absent(t))
	useImportHost(t)
	pass, err := hostchange.NewStackPassphrase()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	f := &importFixture{pass: pass, file: filepath.Join(dir, "shop.tar.age"), folder: filepath.Join(dir, "shop"), handlers: fakeHandlers{
		control.StatusCommand:        statusWith(nil),
		control.StacksListCommand:    func(json.RawMessage) any { return control.NewError(control.CodeNoRepo, "no stack folder") },
		control.ContainerListCommand: func(json.RawMessage) any { return control.ContainerListResult{} },
		control.StackImportCheckCommand: func(raw json.RawMessage) any {
			var a control.StackImportCheckArgs
			_ = json.Unmarshal(raw, &a)
			return control.StackImportCheckResult{Stack: a.Stack, Images: []control.StackImportImage{{Image: "postgres:16", State: control.ImageAvailable}}}
		}}}
	if err := os.WriteFile(f.file, testArchive(t, pass), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := hostchange.NewRegistry()
	if err := reg.Register(hostchange.Definition{ID: hostchange.ActionStackImport, WantsSecret: true, Plan: func(args []string, secret []byte) (hostchange.Plan, error) {
		f.args, f.input = args, secret
		return hostchange.Plan{Sentence: "Import.", NotReversible: "demo", Commands: []hostchange.Command{{Argv: []string{"demo"}}}}, nil
	}}); err != nil {
		t.Fatal(err)
	}
	changeEnv.registry = func() *hostchange.Registry { return reg }
	return f
}

func (f *importFixture) run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	useStdin(t, strings.NewReader(f.pass+"\n"))
	f.args, f.input = nil, nil
	code, out, errOut := run(t, append([]string{"stack", "import", f.file, "--folder", f.folder, "--passphrase-stdin"}, args...)...)
	if strings.Contains(out+errOut, f.pass) {
		t.Error("the passphrase is shown")
	}
	return code, out, errOut
}

func TestStackImportShowsThePreviewAndHandsThePassphraseToTheActionOnly(t *testing.T) {
	f := newImportFixture(t)
	startFakeService(t, f.handlers)
	code, out, errOut := f.run(t, "--confirm", "--yes", "--output", "json")
	if code != 0 || decode(t, out)["result"] != "applied" || decode(t, out)["stack"] != "shop" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if len(f.args) != 3 || f.args[0] != f.file || f.args[1] != f.folder || len(f.args[2]) != 64 {
		t.Errorf("args = %q", f.args)
	}
	var in hostchange.StackImportInput
	if err := json.Unmarshal(f.input, &in); err != nil || in.Passphrase != f.pass {
		t.Errorf("input: %v", err)
	}
	rights, images := strings.Index(errOut, "WHAT THE STACK MAY DO"), strings.Index(errOut, "Images:")
	if rights < 0 || images < rights {
		t.Errorf("the order of the preview: %q", errOut)
	}
	for _, want := range []string{"!! db: privileged true (full control", "!! db: mounts /var/run/docker.sock", "postgres:16: in its registry", "volume shop_db", "postgresql db: loaded", "set up once the stack runs", "route shop.example.test to db, port 5432, certificate acme: NOT set up", "by hand: sudo qhost route add shop.example.test stack shop db 5432"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("%q is missing in %q", want, errOut)
		}
	}
}

func TestStackImportChangesNothingWithoutAConfirmation(t *testing.T) {
	f := newImportFixture(t)
	startFakeService(t, f.handlers)
	if code, _, errOut := f.run(t); code != 2 || bytes.Contains(f.input, []byte(f.pass)) || !strings.Contains(errOut, "WHAT THE STACK MAY DO") {
		t.Errorf("without --confirm: code %d, input %q, stderr %q", code, f.input, errOut)
	}
	code, out, errOut := f.run(t, "--plan", "--output", "json")
	plan := decode(t, out)
	for name, want := range map[string]any{"can_import": true, "blocked": false, "stack": "shop", "folder": f.folder} {
		if code != 0 || plan[name] != want || f.args != nil {
			t.Errorf("--plan: %s = %v, code %d, stderr %q", name, plan[name], code, errOut)
		}
	}
	if code, out, _ := f.run(t, "--plan"); code != 0 || !strings.Contains(out, "Import of the stack shop into "+f.folder) || f.args != nil {
		t.Errorf("--plan as text: code %d, stdout %q", code, out)
	}
}

func TestStackImportRefusesWhatCannotBeImported(t *testing.T) {
	f := newImportFixture(t)
	startFakeService(t, f.handlers)
	if code, _, _ := f.run(t, "--confirm", "--agent"); code == 0 || f.args != nil {
		t.Errorf("an agent: code %d", code)
	}
	good := f.pass
	f.pass = strings.Repeat("x", 12)
	if code, _, errOut := f.run(t, "--confirm", "--yes"); code == 0 || f.args != nil || !strings.Contains(errOut, "does not open") {
		t.Errorf("a wrong passphrase: code %d, stderr %q", code, errOut)
	}
	f.pass = good
	if err := os.Mkdir(f.folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := f.run(t, "--confirm", "--yes"); code == 0 || f.args != nil || !strings.Contains(errOut, "THE IMPORT IS NOT POSSIBLE") || !strings.Contains(errOut, "exists already") {
		t.Errorf("a folder that is there: code %d, stderr %q", code, errOut)
	}
}

func TestStackImportNeedsTheDeployServiceOrTheOption(t *testing.T) {
	f := newImportFixture(t)
	if code, _, errOut := f.run(t, "--confirm", "--yes"); code == 0 || f.args != nil || !strings.Contains(errOut, "--enable-deploy") {
		t.Errorf("without a service: code %d, stderr %q", code, errOut)
	}
	if code, _, errOut := f.run(t, "--confirm", "--yes", "--enable-deploy"); code != 0 || len(f.args) != 4 || f.args[3] != hostchange.StackImportEnableDeploy || !strings.Contains(errOut, "checked only once it is set up") {
		t.Errorf("with the option: code %d, args %q, stderr %q", code, f.args, errOut)
	}
}

func TestTheImportLooksAtTheOtherEngines(t *testing.T) {
	f := newImportFixture(t)
	startFakeService(t, f.handlers)
	o := stackimport.Options{File: f.file, Passphrase: f.pass, Folder: f.folder}
	p, err := newEngineBackend().StackImportPreview(context.Background(), o.File, o.Passphrase, o.Folder, "")
	if err != nil || !p.CanImport() {
		t.Fatalf("%+v, %v", p, err)
	}
	folders.instances = func() ([]deploysetup.Instance, error) { return nil, errors.New("demo") }
	if p, err = previewImport(context.Background(), o); err != nil || !p.CanImport() || len(p.NotChecked) == 0 {
		t.Errorf("engines that cannot be listed: %+v, %v", p.NotChecked, err)
	}
}

func importRequest(t *testing.T, f *importFixture) hostchange.StackImportRequest {
	t.Helper()
	p, err := previewImport(context.Background(), stackimport.Options{File: f.file, Passphrase: f.pass, Folder: f.folder})
	if err != nil {
		t.Fatal(err)
	}
	return hostchange.StackImportRequest{File: f.file, Folder: f.folder, SHA256: p.SHA256}
}

func TestTheStepTakesOnlyTheArchiveOfThePreview(t *testing.T) {
	f := newImportFixture(t)
	startFakeService(t, f.handlers)
	r := importRequest(t, f)
	if err := (stackImporter{}).Check(context.Background(), r, f.pass, true); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.file, testArchive(t, f.pass), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (stackImporter{}).Check(context.Background(), r, f.pass, true); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Errorf("another file: %v", err)
	}
	if _, err := (stackImporter{}).Unpack(context.Background(), r, f.pass, t.TempDir()); err == nil {
		t.Error("another file was unpacked")
	}
	f.handlers[control.StackImportCheckCommand] = func(json.RawMessage) any {
		return control.StackImportCheckResult{Conflicts: []control.StackMoveIssue{{Code: control.StackImportVolume, Reason: "a volume is there", Fix: "Remove it.", Items: []string{"shop_db"}}}}
	}
	if err := (stackImporter{}).Check(context.Background(), importRequest(t, f), f.pass, true); err == nil || !strings.Contains(err.Error(), "a volume is there (shop_db). Remove it.") {
		t.Errorf("a conflict: %v", err)
	}
}

func TestTheImportBindsTheFolderStoppedWithTheFilesOfTheOldHost(t *testing.T) {
	var includes [][]string
	var added control.SourceAddArgs
	startFakeService(t, fakeHandlers{
		control.SourceInspectCommand: func(raw json.RawMessage) any {
			var a control.SourceInspectArgs
			_ = json.Unmarshal(raw, &a)
			includes = append(includes, a.Include)
			return control.SourceInspectResult{Case: control.SourceCaseFiles, Path: a.Path, PlannedFiles: append([]string{"compose.yaml"}, a.Include...),
				Excluded: []control.SourceExcluded{{Path: "README.md", Selectable: true}, {Path: "notes.txt", Selectable: true}, {Path: "secrets.env"}}}
		},
		control.SourceAddCommand: func(raw json.RawMessage) any {
			_ = json.Unmarshal(raw, &added)
			return control.SourceAddResult{}
		}})
	if err := (stackImporter{}).Bind(context.Background(), "/srv/shop", hostchange.StackImportParts{Stack: "shop", Versioned: []string{"README.md", "secrets.env"}}); err != nil {
		t.Fatal(err)
	}
	if len(includes) != 2 || !slices.Equal(includes[1], []string{"README.md"}) || !added.Stopped || added.Path != "/srv/shop" || !slices.Equal(added.Files, []string{"compose.yaml", "README.md"}) || !slices.Equal(added.Include, includes[1]) {
		t.Errorf("includes %q, added %+v", includes, added)
	}
}

func TestTheImportWaitsForItsFirstRun(t *testing.T) {
	old := movePoll
	movePoll = time.Millisecond
	t.Cleanup(func() { movePoll = old })
	for result, want := range map[string]string{engine.ResultSucceeded: "", engine.ResultNotReady: "", engine.ResultFailed: "port is taken"} {
		asked := 0
		startFakeService(t, fakeHandlers{
			control.StackImportStartCommand: func(json.RawMessage) any { return control.DeployResult{ID: "r1", Stack: "shop"} },
			control.RunsCommand: func(json.RawMessage) any {
				if asked++; asked < 3 {
					return control.RunsResult{Runs: []control.RunInfo{{ID: "r0", Result: engine.ResultFailed}}}
				}
				return control.RunsResult{Runs: []control.RunInfo{{ID: "r1", Result: result, Error: "port is taken"}}}
			}})
		note, err := (stackImporter{}).Start(context.Background(), "shop")
		if (err != nil) != (want != "") || err != nil && !strings.Contains(err.Error(), want) || (note != "") != (result == engine.ResultNotReady) || asked != 3 {
			t.Errorf("%s: %q, %v after %d questions", result, note, err, asked)
		}
	}
}

// removingService is a deploy service that removes the imported stack with the results in their order.
func removingService(t *testing.T, bound bool, results ...any) (calls *fakeService, finish *[]control.StackRemoveArgs) {
	t.Helper()
	oldEvery := stackRetryEvery
	stackRetryEvery = time.Millisecond
	t.Cleanup(func() { stackRetryEvery = oldEvery })
	var args []control.StackRemoveArgs
	sources := []control.SourceStatus{{Path: "/srv/other"}}
	if bound {
		sources = append(sources, control.SourceStatus{Path: "/srv/shop"})
	}
	s := startFakeService(t, fakeHandlers{
		control.SourceListCommand: func(json.RawMessage) any { return control.SourceListResult{Sources: sources} },
		control.CancelCommand:     func(json.RawMessage) any { return control.NewError(control.CodeNoRun, "no run") },
		control.StackImportLoadCommand: func(raw json.RawMessage) any {
			if !bytes.Contains(raw, []byte(`"cancel":true`)) {
				t.Error("a load was started")
			}
			return control.StackImportLoadResult{}
		},
		control.StackRemovePlanCommand: func(raw json.RawMessage) any {
			var a control.StackRemovePlanArgs
			if _ = json.Unmarshal(raw, &a); !a.Imported {
				t.Error("the plan does not say that it takes back an import")
			}
			return control.StackRemovePlan{Stack: "shop", Fingerprint: "one"}
		},
		control.StackRemoveCommand: func(raw json.RawMessage) any {
			var a control.StackRemoveArgs
			_ = json.Unmarshal(raw, &a)
			args = append(args, a)
			r := results[0]
			results = results[1:]
			return r
		},
		control.SourceRemoveCommand: func(json.RawMessage) any { return control.SourceRemoveResult{} }})
	return s, &args
}

func TestTheImportIsTakenBackThroughTheDeployService(t *testing.T) {
	done := control.StackRemoveResult{Stack: "shop", Complete: true}
	half := control.StackRemoveResult{Stack: "shop", Parts: []control.StackRemovePart{{Part: control.StackPartFolder, State: control.StackPartFailed, Detail: "not permitted"}}}
	busy := control.NewError(control.CodeRunActive, "a run is active")
	for name, tc := range map[string]struct {
		bound   bool
		results []any
		cleared int
		calls   int
		fail    string
	}{
		"not bound":             {false, nil, 0, 0, ""},
		"at once":               {true, []any{done}, 0, 1, ""},
		"after the run":         {true, []any{busy, busy, done}, 0, 3, ""},
		"with the help of root": {true, []any{half, done}, 1, 2, ""},
		"never":                 {true, []any{half, half}, 1, 2, "not permitted"},
		"gone already":          {true, []any{control.NewError(control.CodeNoSuchStack, "no such stack")}, 0, 1, ""},
	} {
		s, args := removingService(t, tc.bound, tc.results...)
		cleared := 0
		_, err := (stackImporter{}).Remove(context.Background(), hostchange.StackImportRequest{Folder: "/srv/shop"}, "shop", func() error { cleared++; return nil })
		if (err != nil) != (tc.fail != "") || err != nil && !strings.Contains(err.Error(), tc.fail) || cleared != tc.cleared || len(*args) != tc.calls {
			t.Errorf("%s: %v, cleared %d, removals %+v", name, err, cleared, *args)
		}
		for _, a := range *args {
			if !a.Finish || !a.Imported || a.Confirm != "shop" || a.Fingerprint != "one" {
				t.Errorf("%s: %+v", name, a)
			}
		}
		if got := s.count(control.SourceRemoveCommand) == 1; got != (tc.bound && tc.fail == "") {
			t.Errorf("%s: the source was released: %v", name, got)
		}
	}
}

func TestTheAccessToAFolderIsTakenBack(t *testing.T) {
	d := useFolderHost(t)
	useEndpoint(t, channeltest.Absent(t))
	base := t.TempDir()
	first, dir := filepath.Join(base, "first"), filepath.Join(base, "shop")
	if err := errors.Join(os.Mkdir(first, 0o755), os.Mkdir(dir, 0o755)); err != nil {
		t.Fatal(err)
	}
	a, err := (stackImporter{}).Access(context.Background(), dir)
	if err != nil || !a.DropIn || a.Label {
		t.Fatalf("access = %+v, %v", a, err)
	}
	if err := (stackImporter{}).Revoke(context.Background(), dir, a); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(d.root, stackFoldersDropIn)); !os.IsNotExist(err) {
		t.Errorf("a drop-in without a folder is left: %v", err)
	}
	for _, p := range []string{first, dir} {
		if _, err := (stackImporter{}).Access(context.Background(), p); err != nil {
			t.Fatal(err)
		}
	}
	restarts := d.waited
	if err := (stackImporter{}).Revoke(context.Background(), dir, a); err != nil || d.waited != restarts+1 {
		t.Errorf("revoke: %v, %d restarts", err, d.waited-restarts)
	}
	if text := d.dropIn(t); !hasEntry(text, first) || hasEntry(text, dir) {
		t.Errorf("drop-in = %q", text)
	}
	if b, err := (stackImporter{}).Access(context.Background(), first); err != nil || b.DropIn {
		t.Errorf("an entry that was there counts as made: %+v, %v", b, err)
	}
}

func TestTheSELinuxRuleOfAFolderIsTakenBack(t *testing.T) {
	useFolderHost(t)
	dir := filepath.Join(t.TempDir(), "shop")
	commands := useStackSELinux(t, "1", "var_t", dir)
	if err := (stackImporter{}).Revoke(context.Background(), dir, hostchange.StackImportAccess{Label: true}); err != nil || !slices.Equal(*commands, []string{"semanage fcontext --delete " + dir + "(/.*)?"}) {
		t.Errorf("%v, commands %q", err, *commands)
	}
}
