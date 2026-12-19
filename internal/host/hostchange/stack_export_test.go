package hostchange

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// fakeExport stands in for the deploy service and records what it was asked.
type fakeExport struct {
	parts                       StackExportParts
	checkErr, prepErr, finalErr error
	abortErr                    error
	calls                       []string
	engine                      *RootlessEngine
}

func (f *fakeExport) Engine(ctx context.Context, id string) (context.Context, *RootlessEngine, error) {
	f.calls = append(f.calls, "engine "+id)
	if f.engine == nil {
		return ctx, nil, errors.New("no such engine")
	}
	return ctx, f.engine, nil
}

func (f *fakeExport) Check(context.Context, StackExportRequest) error {
	f.calls = append(f.calls, "check")
	return f.checkErr
}
func (f *fakeExport) Prepare(_ context.Context, r StackExportRequest) (StackExportParts, error) {
	f.calls = append(f.calls, "prepare "+r.Stack)
	return f.parts, f.prepErr
}
func (f *fakeExport) Finish(_ context.Context, _ StackExportRequest, commit string) error {
	f.calls = append(f.calls, "finish "+commit)
	return f.finalErr
}
func (f *fakeExport) Abort(_ context.Context, stack string, start bool) error {
	call := "abort " + stack
	if start {
		call = "start " + stack
	}
	f.calls = append(f.calls, call)
	return f.abortErr
}

type exportWorld struct {
	*fakeExport
	runner     *Runner
	passphrase string
	// out is a folder for the archive, journal the folder of the journal.
	out, journal string
}

func newExportWorld(t *testing.T) *exportWorld {
	t.Helper()
	dir := t.TempDir()
	pass, err := NewStackPassphrase()
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeExport{parts: StackExportParts{Running: true, Commit: "c0ffee", Source: "/srv/stacks", Dumps: DeployExportDir + "/shop",
		Volumes: []StackVolume{{Name: "shop_db", Mountpoint: volumeData("shop_db")}},
		Write: func(_ context.Context, w io.Writer, p string) error {
			_, err := fmt.Fprintf(w, "archive opened by %d characters", len(p))
			return err
		},
		Verify: func(r io.Reader, p string) error {
			b, err := io.ReadAll(r)
			if err == nil && (p != pass || string(b) != "archive opened by 39 characters") {
				err = errors.New("not the archive")
			}
			return err
		}}}
	old := stackExport
	stackExport = f
	t.Cleanup(func() { stackExport = old })
	w := &exportWorld{fakeExport: f, passphrase: pass, out: filepath.Join(dir, "out"), journal: filepath.Join(dir, "host", "journal")}
	if err := os.Mkdir(w.out, 0o755); err != nil {
		t.Fatal(err)
	}
	j, err := OpenJournal(w.journal, os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	reg := NewRegistry()
	if err := registerStackExportAction(reg); err != nil {
		t.Fatal(err)
	}
	w.runner = &Runner{Registry: reg, Journal: j, Exec: SystemExecutor{}, SudoUID: os.Getuid(), Now: time.Now}
	return w
}

func (w *exportWorld) input() []byte {
	b, _ := json.Marshal(StackExportInput{Passphrase: w.passphrase, Confirm: backuptarget.ConfirmPart(w.passphrase)})
	return b
}

func (w *exportWorld) apply(args ...string) (Result, error) {
	return w.runner.Apply(context.Background(), ActionStackExport, args, w.input())
}

// clean fails when the passphrase is in the result or anywhere in the journal.
func (w *exportWorld) clean(t *testing.T, res Result) {
	t.Helper()
	b, err := json.Marshal(res)
	if err != nil || bytes.Contains(b, []byte(w.passphrase)) {
		t.Errorf("the result holds the passphrase: %s, %v", b, err)
	}
	files, err := filepath.Glob(filepath.Join(w.journal, "*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no journal: %v", err)
	}
	for _, f := range files {
		if data, err := os.ReadFile(f); err != nil || bytes.Contains(data, []byte(w.passphrase)) {
			t.Errorf("%s holds the passphrase or cannot be read: %v", f, err)
		}
	}
}

// empty fails when the folder of the archive holds anything but keep.
func (w *exportWorld) empty(t *testing.T, keep ...string) {
	t.Helper()
	entries, err := os.ReadDir(w.out)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !slices.Contains(keep, e.Name()) {
			t.Errorf("%s is left", e.Name())
		}
	}
}

func TestStackExportWritesAPrivateFileAndTheStackStaysStopped(t *testing.T) {
	w := newExportWorld(t)
	file := filepath.Join(w.out, "shop.tar.age")
	res, err := w.apply("shop", file)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v, %v", res, err)
	}
	if want := []string{"check", "prepare shop", "finish c0ffee"}; !slices.Equal(w.calls, want) {
		t.Errorf("calls = %v, want %v", w.calls, want)
	}
	info, err := os.Stat(file)
	if err != nil || info.Mode() != 0o600 {
		t.Fatalf("%v, %v", info, err)
	}
	w.empty(t, "shop.tar.age")
	w.clean(t, res)
	if res.Entry.Reversible || !strings.Contains(res.Entry.Commands[0], "stop shop "+file+" < <passphrase>") {
		t.Errorf("entry = %+v", res.Entry)
	}
}

func TestStackExportStartsTheStackAgainAfterEveryFailureAndLeavesNoFile(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(w *exportWorld)
		want   []string
	}{
		"the write fails": {func(w *exportWorld) {
			w.parts.Write = func(_ context.Context, out io.Writer, _ string) error {
				_, _ = io.WriteString(out, "half")
				return errors.New("no space left")
			}
		}, []string{"start shop"}},
		"the archive is damaged":  {func(w *exportWorld) { w.parts.Verify = func(io.Reader, string) error { return errors.New("cut off") } }, []string{"start shop"}},
		"a volume lies elsewhere": {func(w *exportWorld) { w.parts.Volumes[0].Mountpoint = "/etc" }, []string{"start shop"}},
		"the dumps lie elsewhere": {func(w *exportWorld) { w.parts.Dumps = "/etc" }, []string{"start shop"}},
		"the stack changed":       {func(w *exportWorld) { w.finalErr = errors.New("changed") }, []string{"finish c0ffee", "start shop"}},
		"it was stopped before":   {func(w *exportWorld) { w.finalErr, w.parts.Running = errors.New("changed"), false }, []string{"finish c0ffee", "abort shop"}},
		"the service refuses":     {func(w *exportWorld) { w.prepErr = errors.New("no dump") }, nil},
	} {
		t.Run(name, func(t *testing.T) {
			w := newExportWorld(t)
			tc.change(w)
			res, err := w.apply("shop", filepath.Join(w.out, "shop.tar.age"))
			if err != nil || res.Entry.Result != ResultFailed {
				t.Fatalf("%+v, %v", res, err)
			}
			if want := append([]string{"check", "prepare shop"}, tc.want...); !slices.Equal(w.calls, want) {
				t.Errorf("calls = %v, want %v", w.calls, want)
			}
			w.empty(t)
			w.clean(t, res)
		})
	}
}

func TestStackExportSaysWhenTheStackDidNotStartAgain(t *testing.T) {
	w := newExportWorld(t)
	w.finalErr, w.abortErr = errors.New("changed"), errors.New("no engine")
	res, err := w.apply("shop", filepath.Join(w.out, "shop.tar.age"))
	if err != nil || !strings.Contains(res.Entry.Error, "sudo qhost stack start shop") || !strings.Contains(res.Entry.Error, "no engine") {
		t.Errorf("%+v, %v", res, err)
	}
}

func TestStackExportLeavesARunningStackAloneWithKeepRunning(t *testing.T) {
	w := newExportWorld(t)
	w.finalErr = errors.New("changed")
	res, err := w.apply("shop", filepath.Join(w.out, "shop.tar.age"), StackExportKeepRunning)
	if err != nil || res.Entry.Result != ResultFailed || w.calls[len(w.calls)-1] != "abort shop" {
		t.Errorf("%+v, %v, %v", res, err, w.calls)
	}
	if !strings.Contains(res.Entry.Sentence, "need not fit together") {
		t.Errorf("sentence = %s", res.Entry.Sentence)
	}
}

func TestStackExportNeverReplacesAFileOrALinkAndStopsNothingForIt(t *testing.T) {
	w := newExportWorld(t)
	there, link := filepath.Join(w.out, "there.tar.age"), filepath.Join(w.out, "link.tar.age")
	if err := os.WriteFile(there, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(w.out, "gone"), link); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{there, link} {
		if _, err := w.apply("shop", file); err == nil || len(w.calls) != 0 {
			t.Errorf("%s: %v, calls %v", file, err, w.calls)
		}
	}
	if b, err := os.ReadFile(there); err != nil || string(b) != "mine" {
		t.Errorf("the file was replaced: %q, %v", b, err)
	}
	// One that appears while the archive is written is not replaced either, and the stack starts again.
	late := filepath.Join(w.out, "late.tar.age")
	stackExport = lateFile{w.fakeExport, late}
	res, err := w.apply("shop", late)
	if err != nil || res.Entry.Result != ResultFailed || w.calls[len(w.calls)-1] != "start shop" {
		t.Errorf("%+v, %v, %v", res, err, w.calls)
	}
	if b, err := os.ReadFile(late); err != nil || string(b) != "late" {
		t.Errorf("the file was replaced: %q, %v", b, err)
	}
	w.empty(t, "there.tar.age", "link.tar.age", "late.tar.age")
}

// lateFile puts a file at the place of the archive just before it gets its name.
type lateFile struct {
	*fakeExport
	file string
}

func (l lateFile) Finish(ctx context.Context, r StackExportRequest, commit string) error {
	if err := os.WriteFile(l.file, []byte("late"), 0o600); err != nil {
		return err
	}
	return l.fakeExport.Finish(ctx, r, commit)
}

func TestStackExportRefusalOfTheServiceRunsNothing(t *testing.T) {
	w := newExportWorld(t)
	w.checkErr = errors.New("a bind mount lies outside")
	_, err := w.apply("shop", filepath.Join(w.out, "shop.tar.age"))
	if ref, ok := isRefusal(err); !ok || !strings.Contains(ref.Msg, "bind mount") || !slices.Equal(w.calls, []string{"check"}) {
		t.Errorf("%v, calls %v", err, w.calls)
	}
}

func TestStackExportRefusesBadArgumentsAndAnUnconfirmedPassphrase(t *testing.T) {
	w := newExportWorld(t)
	for _, args := range [][]string{
		{"shop"}, {"shop", "/srv/x.tar"}, {"shop", "/srv/.tar.age"}, {"shop", "x.tar.age"}, {"../shop", "/srv/x.tar.age"},
		{"shop", "/srv/x.tar.age", "now"}, {"shop", dockerVolumes + "/x/_data/x.tar.age"}, {"shop", deployStateDir + "/x.tar.age"}, {"shop", RestoreStage + "/x.tar.age"},
	} {
		if _, err := planStackExport(args, w.input()); err == nil {
			t.Errorf("%v: accepted", args)
		}
	}
	for _, in := range []string{``, `{}`, `{"passphrase":"` + w.passphrase + `","confirm":"nope"}`, `{"passphrase":"short","confirm":"short"}`} {
		if _, err := planStackExport([]string{"shop", "/srv/x.tar.age"}, []byte(in)); err == nil || strings.Contains(err.Error(), w.passphrase) {
			t.Errorf("input %q: %v", in, err)
		}
	}
	if _, err := w.runner.Registry.Preview(ActionStackExport, []string{"shop", "/srv/x.tar.age"}); err != nil {
		t.Errorf("preview: %v", err)
	}
}

func TestStackExportStartsTheStackAgainAfterAnInterrupt(t *testing.T) {
	w := newExportWorld(t)
	w.parts.Write = func(ctx context.Context, _ io.Writer, _ string) error {
		if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	}
	res, err := w.apply("shop", filepath.Join(w.out, "shop.tar.age"))
	if err != nil || !strings.Contains(res.Entry.Error, "the export was interrupted; the stack shop was started again") || w.calls[len(w.calls)-1] != "start shop" {
		t.Errorf("%+v, %v, %v", res, err, w.calls)
	}
	w.empty(t)
}
