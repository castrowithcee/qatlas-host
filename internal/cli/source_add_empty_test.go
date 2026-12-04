package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func emptyInspect() control.SourceInspectResult {
	return control.SourceInspectResult{Case: control.SourceCaseEmpty, Access: &control.SourceAccess{Mode: "0755"}}
}

// addRecorder answers source.add and keeps the arguments of the calls.
type addRecorder struct {
	mu   sync.Mutex
	args []control.SourceAddArgs
}

func (r *addRecorder) handlers(inspect control.SourceInspectResult) fakeHandlers {
	h := addHandlers(inspect)
	h[control.SourceAddCommand] = func(raw json.RawMessage) any {
		var a control.SourceAddArgs
		_ = json.Unmarshal(raw, &a)
		r.mu.Lock()
		r.args = append(r.args, a)
		r.mu.Unlock()
		return control.SourceAddResult{ID: "src-1", Path: a.Path, Kind: control.SourceKindLocal, Head: "abc1234"}
	}
	return h
}

// wantEmptyPreview checks that an unconfirmed add names its effect and creates nothing.
func wantEmptyPreview(t *testing.T, d *hostDouble, rec *addRecorder, dir string) {
	t.Helper()
	code, _, stderr := run(t, "source", "add", dir)
	if code != 2 || !strings.Contains(stderr, "confirmation-required") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	for _, want := range []string{"Case empty", "Create the empty stack folder " + dir, "owner", "0755", "branch main, no remote", "empty tree", "local source"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("preview lacks %q:\n%s", want, stderr)
		}
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) || d.dropIn(t) != "" || len(rec.args) != 0 {
		t.Fatalf("an unconfirmed add changed something: %v", err)
	}
}

// wantEmptyAdded checks the result of a confirmed add: folder, owner, drop-in and the one source.add call.
func wantEmptyAdded(t *testing.T, d *hostDouble, rec *addRecorder, dir, stdout string) {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal([]byte(stdout), &got); err != nil || got["id"] != "src-1" || got["kind"] != "local" {
		t.Fatalf("result %q, err %v", stdout, err)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() || info.Mode().Perm() != folderMode {
		t.Fatalf("folder = %v, %v", info, err)
	}
	if !d.chowned || !strings.Contains(d.dropIn(t), dir) {
		t.Fatalf("owner asked %v, drop-in %q", d.chowned, d.dropIn(t))
	}
	if len(rec.args) != 1 || rec.args[0].Path != dir || rec.args[0].URL != "" || len(rec.args[0].Files) != 0 {
		t.Fatalf("source.add calls = %+v", rec.args)
	}
}

func TestSourceAddOfAMissingFolderWithoutAURLCreatesAnEmptyStackFolder(t *testing.T) {
	d := useFolderHost(t)
	dir := filepath.Join(t.TempDir(), "stacks")
	rec := &addRecorder{}
	startFakeService(t, rec.handlers(emptyInspect()))
	useStdin(t, strings.NewReader(""))

	wantEmptyPreview(t, d, rec, dir)

	code, stdout, stderr := run(t, "source", "add", dir, "--yes", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	wantEmptyAdded(t, d, rec, dir, stdout)
}

func TestSourceAddOfAnEmptyFolderKeepsItAndDoesNotAskForAnAddress(t *testing.T) {
	d := useFolderHost(t)
	dir := t.TempDir()
	rec := &addRecorder{}
	startFakeService(t, rec.handlers(emptyInspect()))
	useStdin(t, strings.NewReader(""))

	code, _, stderr := run(t, "source", "add", dir, "--yes")
	if code != 0 || strings.Contains(stderr, "SSH address") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("the client wrote into the folder: %v, %v", entries, err)
	}
	if !strings.Contains(d.dropIn(t), dir) || len(rec.args) != 1 {
		t.Fatalf("drop-in %q, calls %+v", d.dropIn(t), rec.args)
	}
}

func TestSourceInspectShowsTheEmptyCase(t *testing.T) {
	useFolderHost(t)
	folders.euid = func() int { return 1000 }
	startFakeInspect(t, func(a control.SourceInspectArgs) control.SourceInspectResult {
		r := emptyInspect()
		r.Path = a.Path
		r.Stacks = []control.SourceStack{}
		return r
	})
	code, stdout, stderr := run(t, "source", "inspect", "/srv/empty")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "empty") || strings.Contains(stdout, "--url") {
		t.Fatalf("text: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr = run(t, "source", "inspect", "/srv/empty", "--output", "json")
	var got struct {
		Case     string `json:"case"`
		NeedsURL bool   `json:"needs_url"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); code != 0 || stderr != "" || err != nil || got.Case != "empty" || got.NeedsURL {
		t.Fatalf("json: code %d, stdout %q, stderr %q, err %v", code, stdout, stderr, err)
	}
}

// A proposal that an older version stored carries only its path, with an address when it had one. It is approved
// as it is: with no address and a missing folder the folder is now created empty.
func TestAStoredSourceAddProposalInTheOlderFormatCanStillBeApproved(t *testing.T) {
	d := useFolderHost(t)
	dir := filepath.Join(t.TempDir(), "stacks")
	env := &approveEnv{dir: dir, inspect: func(int) control.SourceInspectResult { return emptyInspect() }}
	env.extra = fakeHandlers{
		control.ProposalShowCommand: func(json.RawMessage) any {
			env.note("show")
			info := proposalInfo(approveID, control.ProposalOpen)
			info.Fingerprint = "fp-one"
			return control.ProposalShowResult{ProposalInfo: info, Content: json.RawMessage(`{"path":"` + dir + `"}`)}
		},
	}
	startApproveEnv(t, env)
	useTerminalStdin(t, "y\n")

	code, stdout, stderr := run(t, "proposal", "approve", approveID, "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got, want := env.history(), "show,inspect,show,inspect,approve,add,result"; got != want {
		t.Fatalf("order %q, want %q", got, want)
	}
	if !env.result.Applied || env.result.Fingerprint != "fp-one" || !strings.Contains(d.dropIn(t), dir) {
		t.Fatalf("result %+v, drop-in %q", env.result, d.dropIn(t))
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
}
