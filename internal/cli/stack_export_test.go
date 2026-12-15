package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/dbdump"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
)

// stackExportFixture runs as root with a stand-in of the action and of the deploy service and a terminal that types
// answer(passphrase).
type stackExportFixture struct {
	args       []string
	input      []byte
	passphrase string
	prepared   []bool
	checkErr   error
}

func newStackExportFixture(t *testing.T, answer func(string) string) *stackExportFixture {
	t.Helper()
	useRegularBackupActions(t)
	pass, err := hostchange.NewStackPassphrase()
	if err != nil {
		t.Fatal(err)
	}
	f := &stackExportFixture{passphrase: pass}
	reg := hostchange.NewRegistry()
	if err := reg.Register(hostchange.Definition{ID: hostchange.ActionStackExport, WantsSecret: true, Plan: func(args []string, secret []byte) (hostchange.Plan, error) {
		f.args, f.input = args, secret
		return hostchange.Plan{Sentence: "Export.", NotReversible: "demo", Commands: []hostchange.Command{{Argv: []string{"demo"}}}}, nil
	}}); err != nil {
		t.Fatal(err)
	}
	changeEnv.registry = func() *hostchange.Registry { return reg }
	term := filepath.Join(t.TempDir(), "terminal")
	if err := os.WriteFile(term, []byte(answer(pass)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldIn, oldTerm, oldPass, oldPrepare := stdinStream, isTerminal, newStackPassphrase, prepareExport
	t.Cleanup(func() {
		stdinStream, isTerminal, newStackPassphrase, prepareExport = oldIn, oldTerm, oldPass, oldPrepare
	})
	stdinStream = func() io.Reader {
		in, err := os.Open(term)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { in.Close() })
		return in
	}
	isTerminal = func(*os.File) bool { return true }
	newStackPassphrase = func() (string, error) { return pass, nil }
	prepareExport = func(_ context.Context, _ hostchange.StackExportRequest, checkOnly bool) (control.StackExportParts, error) {
		f.prepared = append(f.prepared, checkOnly)
		return control.StackExportParts{Check: control.StackMoveCheckResult{Warnings: []control.StackMoveIssue{{Code: "webhook", Reason: "a webhook calls this stack", Fix: "Add a new one."}}}}, f.checkErr
	}
	return f
}

func TestStackExportShowsThePassphraseOnceAndHandsItToTheActionOnly(t *testing.T) {
	f := newStackExportFixture(t, backuptarget.ConfirmPart)
	code, out, errOut := run(t, "stack", "export", "shop", "/srv/shop.tar.age", "--keep-running", "--confirm", "--output", "json")
	if code != 0 || decode(t, out)["result"] != "applied" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if want := []string{"shop", "/srv/shop.tar.age", hostchange.StackExportKeepRunning}; !slices.Equal(f.args, want) || !slices.Equal(f.prepared, []bool{true}) {
		t.Errorf("args %q, want %q, prepared %v", f.args, want, f.prepared)
	}
	var in hostchange.StackExportInput
	if err := json.Unmarshal(f.input, &in); err != nil || in.Passphrase != f.passphrase {
		t.Errorf("input: %v", err)
	}
	if strings.Count(errOut, f.passphrase) != 1 || strings.Contains(out, f.passphrase) {
		t.Errorf("the passphrase must show once on the terminal only: stdout %q, stderr %q", out, errOut)
	}
	if !strings.Contains(errOut, "a webhook calls this stack") || !strings.Contains(errOut, "no command shows it again") {
		t.Errorf("stderr %q", errOut)
	}
}

func TestStackExportRunsNothingWithoutTheConfirmationsOrAfterARefusal(t *testing.T) {
	line := []string{"stack", "export", "shop", "/srv/shop.tar.age"}
	f := newStackExportFixture(t, func(string) string { return "nope" })
	if code, _, errOut := run(t, append(line, "--confirm")...); code == 0 || f.input != nil || !strings.Contains(errOut, "confirmation-declined") {
		t.Errorf("not confirmed: code %d, stderr %q", code, errOut)
	}
	f = newStackExportFixture(t, backuptarget.ConfirmPart)
	if code, _, errOut := run(t, line...); code != 2 || strings.Contains(errOut, f.passphrase) || f.prepared != nil {
		t.Errorf("without --confirm: code %d, stderr %q", code, errOut)
	}
	f = newStackExportFixture(t, backuptarget.ConfirmPart)
	f.checkErr = control.NewError(control.CodeInvalid, "a bind mount lies outside")
	if code, _, errOut := run(t, append(line, "--confirm")...); code == 0 || f.input != nil || strings.Contains(errOut, f.passphrase) || !strings.Contains(errOut, "bind mount") {
		t.Errorf("refused: code %d, stderr %q", code, errOut)
	}
}

// The host part cannot import the dumps and the archive, so it names the folder and the suffix itself.
func TestTheExportOfAStackFindsTheDumpsWhereTheDeployServiceKeepsThem(t *testing.T) {
	if hostchange.DeployExportDir != filepath.Join(service.DefaultStateDir, dbdump.ExportDirName) || hostchange.StackArchiveSuffix != stackarchive.Suffix {
		t.Errorf("the host part names %s and %s", hostchange.DeployExportDir, hostchange.StackArchiveSuffix)
	}
}

func TestPrepareStartsTheStackAgainWhenTheAnswerIsLost(t *testing.T) {
	oldPrepare, oldFinish := prepareExport, finishExport
	t.Cleanup(func() { prepareExport, finishExport = oldPrepare, oldFinish })
	var ended []control.StackExportFinishArgs
	finishExport = func(_ context.Context, a control.StackExportFinishArgs) error { ended = append(ended, a); return nil }
	for _, tc := range []struct {
		err     error
		running bool
		want    int
	}{
		{errors.New("connection reset"), true, 1}, {errors.New("connection reset"), false, 0}, {control.NewError(control.CodeBackupFailed, "no dump"), true, 0},
	} {
		ended = nil
		prepareExport = func(_ context.Context, _ hostchange.StackExportRequest, checkOnly bool) (control.StackExportParts, error) {
			if checkOnly {
				return control.StackExportParts{Running: tc.running}, nil
			}
			return control.StackExportParts{}, tc.err
		}
		_, err := stackExporter{}.Prepare(context.Background(), hostchange.StackExportRequest{Stack: "shop"})
		if !errors.Is(err, tc.err) || len(ended) != tc.want || (tc.want == 1 && !ended[0].Start) {
			t.Errorf("%v: %v, ended %+v", tc.err, err, ended)
		}
	}
}

func TestExportContentNamesWhatTheImportNeeds(t *testing.T) {
	c := exportContent(control.StackExportParts{
		Check: control.StackMoveCheckResult{Engine: "system", Routes: []control.StackMoveRoute{{Domain: "shop.example.test", Service: "web"}},
			Ports:      []control.StackMovePort{{Service: "web", Port: 8080, Open: true, Reason: "shop"}},
			Blocks:     []control.StackMoveIssue{{Code: control.StackMoveRootStack, Condition: control.StackMoveIntoExisting}},
			NotChecked: []control.StackMoveUnchecked{{What: "images", Reason: "no engine"}}},
		Source: "/srv/stacks", Folder: "shop", Settings: ".qatlas/qhost/shop.yaml", Commit: "c0ffee", Architecture: "linux/amd64", DumpDir: "/d", Versioned: []string{"compose.yaml"},
		Volumes: []control.StackExportVolume{{Key: "db", Name: "shop_db", Mountpoint: "/v"}, {Key: "new", Name: "shop_new", Missing: true}},
		Dumps:   []control.DumpInfo{{Service: "db", Kind: "postgresql", File: "db.sql", State: control.DumpSaved}},
	}, hostchange.StackExportRequest{Stack: "shop"})
	m := c.Manifest
	if !m.Stopped || c.Live || m.Stack != "shop" || m.Routes[0].Domain != "shop.example.test" || m.Ports[0].Reason != "shop" || m.Warnings[0].Condition == "" ||
		m.NotChecked[0].Code != "images" || len(m.Volumes) != 2 || len(c.Volumes) != 1 || c.Volumes["db"] != "/v" || m.Dumps[0].File != "db.sql" || m.Commit != "c0ffee" {
		t.Errorf("content = %+v", c)
	}
}

func TestPreparedStackBecomesAnArchiveThatOpensWithItsPassphraseOnly(t *testing.T) {
	old, src := prepareExport, t.TempDir()
	t.Cleanup(func() { prepareExport = old })
	if err := os.MkdirAll(filepath.Join(src, "shop"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "shop", "compose.yaml"), []byte("services: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	prepareExport = func(context.Context, hostchange.StackExportRequest, bool) (control.StackExportParts, error) {
		return control.StackExportParts{Source: src, Folder: "shop", Commit: "c0ffee", Volumes: []control.StackExportVolume{{Key: "new", Name: "shop_new", Missing: true}}}, nil
	}
	parts, err := stackExporter{}.Prepare(context.Background(), hostchange.StackExportRequest{Stack: "shop"})
	if err != nil || parts.Commit != "c0ffee" || len(parts.Volumes) != 0 {
		t.Fatalf("%+v, %v", parts, err)
	}
	pass, err := hostchange.NewStackPassphrase()
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := parts.Write(context.Background(), &b, pass); err != nil {
		t.Fatal(err)
	}
	if err := parts.Verify(bytes.NewReader(b.Bytes()), pass); err != nil {
		t.Error(err)
	}
	if err := parts.Verify(bytes.NewReader(b.Bytes()), pass+"x"); !errors.Is(err, stackarchive.ErrPassphrase) {
		t.Errorf("another passphrase: %v", err)
	}
}
