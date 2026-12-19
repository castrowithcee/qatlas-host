package hostchange

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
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

	"filippo.io/age"
)

func handoverKey(t *testing.T) *age.X25519Identity {
	t.Helper()
	key, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// handoverFolder makes the folder of a handover with its empty archive.
func handoverFolder(t *testing.T, root string) (file string) {
	t.Helper()
	dir := filepath.Join(root, "handover", "m-"+strings.Repeat("0a", 16))
	file = filepath.Join(dir, "stack.tar.age")
	if err := errors.Join(os.MkdirAll(dir, 0o700), os.WriteFile(file, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	return file
}

// handoverExport is an export for the key of another host; passphrase is the receipt, so that clean looks for it.
type handoverExport struct {
	*exportWorld
	file, recipient string
	h               *StackHandover
}

func newHandoverExport(t *testing.T) *handoverExport {
	t.Helper()
	w := newExportWorld(t)
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	w.passphrase = hex.EncodeToString(raw)
	x := &handoverExport{exportWorld: w, file: handoverFolder(t, w.out), recipient: handoverKey(t).Recipient().String(), h: &StackHandover{MaxBytes: 1 << 20}}
	w.parts.Verify = nil
	w.parts.Write = func(_ context.Context, out io.Writer, receipt string) error {
		if receipt != w.passphrase {
			return errors.New("not the receipt")
		}
		_, err := io.WriteString(out, "encrypted")
		return err
	}
	w.parts.Archive = func(flag int) (*os.File, error) { return os.OpenFile(x.file, flag, 0) }
	return x
}

func (x *handoverExport) run(ctx context.Context, args ...string) (Result, error) {
	in, _ := json.Marshal(StackExportInput{Receipt: x.passphrase})
	return x.runner.Apply(ctx, ActionStackExport, append([]string{"shop", x.file, StackExportRecipient + x.recipient}, args...), in)
}

func (x *handoverExport) with() context.Context {
	return WithStackHandover(context.Background(), x.h)
}

func TestTheExportOfAHandoverWritesTheArchiveForItsKeyAndLeavesTheStackStopped(t *testing.T) {
	x := newHandoverExport(t)
	res, err := x.run(x.with())
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v, %v", res, err)
	}
	if want := []string{"check", "prepare shop", "finish c0ffee"}; !slices.Equal(x.calls, want) {
		t.Errorf("calls = %v, want %v", x.calls, want)
	}
	sum := sha256.Sum256([]byte("encrypted"))
	if x.h.Size != 9 || x.h.SHA256 != hex.EncodeToString(sum[:]) {
		t.Errorf("handover = %+v", x.h)
	}
	x.clean(t, res)
	e := res.Entry
	if !strings.HasSuffix(e.Commands[0], StackExportRecipient+x.recipient+" shop "+x.file+" < <receipt>") || strings.Contains(e.Sentence, "passphrase") || !strings.Contains(e.Sentence, x.recipient) {
		t.Errorf("entry = %+v", e)
	}
}

func TestAFailedExportOfAHandoverSaysWhetherTheStackRunsAgain(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(x *handoverExport)
		last   string
		back   bool
	}{
		"the write fails": {func(x *handoverExport) {
			x.parts.Write = func(context.Context, io.Writer, string) error { return errors.New("no space left") }
		}, "start shop", true},
		"it is too large": {func(x *handoverExport) { x.h.MaxBytes = 4 }, "start shop", true},
		"the disk has something else": {func(x *handoverExport) {
			x.parts.Archive = func(flag int) (*os.File, error) {
				if flag == os.O_RDONLY {
					if err := os.WriteFile(x.file, []byte("enCrypted"), 0o600); err != nil {
						return nil, err
					}
				}
				return os.OpenFile(x.file, flag, 0)
			}
		}, "start shop", true},
		"the stack changed":       {func(x *handoverExport) { x.finalErr = errors.New("changed") }, "start shop", true},
		"it does not start again": {func(x *handoverExport) { x.finalErr, x.abortErr = errors.New("changed"), errors.New("no engine") }, "start shop", false},
		"it did not run":          {func(x *handoverExport) { x.finalErr, x.parts.Running = errors.New("changed"), false }, "abort shop", true},
		"the service refuses":     {func(x *handoverExport) { x.prepErr = errors.New("no dump") }, "prepare shop", false},
		"it is interrupted": {func(x *handoverExport) {
			x.parts.Write = func(ctx context.Context, _ io.Writer, _ string) error {
				if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
					return err
				}
				<-ctx.Done()
				return ctx.Err()
			}
		}, "start shop", true},
	} {
		x := newHandoverExport(t)
		tc.change(x)
		res, err := x.run(x.with())
		if err != nil || res.Entry.Result != ResultFailed || x.calls[len(x.calls)-1] != tc.last || x.h.Restored != tc.back || x.h.SHA256 != "" && name != "the stack changed" && name != "it does not start again" && name != "it did not run" {
			t.Errorf("%s: %+v, %v, calls %v, handover %+v", name, res.Entry, err, x.calls, x.h)
		}
		x.clean(t, res)
	}
}

func TestOnlyTheApprovalOfAHandoverRunsItsWork(t *testing.T) {
	x := newHandoverExport(t)
	if _, err := x.run(context.Background()); err == nil || !strings.Contains(err.Error(), "only the approval of a handover") || len(x.calls) != 0 {
		t.Errorf("export: %v, calls %v", err, x.calls)
	}
	w := newHandoverImport(t)
	if _, err := w.run(context.Background()); err == nil || !strings.Contains(err.Error(), "only the approval of a handover") || len(w.calls) != 0 {
		t.Errorf("import: %v, calls %v", err, w.calls)
	}
}

func TestTheArgumentsOfAHandoverAreChecked(t *testing.T) {
	x := newHandoverExport(t)
	receipt, _ := json.Marshal(StackExportInput{Receipt: x.passphrase})
	to := StackExportRecipient + x.recipient
	for _, args := range [][]string{
		{"shop", "/srv/shop.tar.age", to}, {"shop", x.file, StackExportRecipient + "age1x"}, {"shop", x.file, to, to}, {"shop", x.file, to, StackExportKeepRunning}, {"shop", x.file, StackExportKeepRunning, to},
		{"shop", filepath.Dir(x.file) + "/../" + filepath.Base(filepath.Dir(x.file)) + "/stack.tar.age", to},
	} {
		if _, err := planStackExport(args, receipt); err == nil {
			t.Errorf("%v: accepted", args)
		}
	}
	for _, in := range []string{`{}`, `{"receipt":"x"}`, `{"passphrase":"` + x.passphrase + `"}`} {
		if _, err := planStackExport([]string{"shop", x.file, to}, []byte(in)); err == nil || strings.Contains(err.Error(), x.passphrase) {
			t.Errorf("input %q: %v", in, err)
		}
	}
	// A receipt does not stand for the passphrase of an export by hand.
	if _, err := planStackExport([]string{"shop", "/srv/shop.tar.age"}, receipt); err == nil {
		t.Error("an export by hand took a receipt")
	}
	sum := strings.Repeat("ab", 32)
	key, _ := json.Marshal(StackImportInput{Identity: handoverKey(t).String()})
	for _, args := range [][]string{
		{"/srv/shop.tar.age", "/srv/shop", sum, StackImportHandover}, {x.file, "/srv/shop", sum, StackImportHandover, StackImportHandover}, {x.file, "/srv/shop", sum, StackImportHandover, StackImportEnableDeploy},
	} {
		if _, err := planStackImport(args, key); err == nil {
			t.Errorf("%v: accepted", args)
		}
	}
	for _, in := range []string{`{}`, `{"passphrase":"demo-demo"}`, `{"identity":"AGE-SECRET-KEY-1"}`} {
		if _, err := planStackImport([]string{x.file, "/srv/shop", sum, StackImportHandover}, []byte(in)); err == nil {
			t.Errorf("input %q: accepted", in)
		}
	}
	reg := NewRegistry()
	if err := errors.Join(registerStackExportAction(reg), registerStackImportAction(reg)); err != nil {
		t.Fatal(err)
	}
	for action, args := range map[string][]string{ActionStackExport: {"shop", x.file, to}, ActionStackImport: {x.file, "/srv/shop", sum, StackImportHandover}} {
		if _, err := reg.Preview(action, args); err != nil {
			t.Errorf("preview of %s: %v", action, err)
		}
	}
}

// handoverImport is an import with the key of a handover; pass is that key.
type handoverImport struct {
	*importWorld
	h *StackHandover
}

func newHandoverImport(t *testing.T) *handoverImport {
	t.Helper()
	w := newImportWorld(t)
	w.file, w.pass = handoverFolder(t, w.root), handoverKey(t).String()
	if err := os.WriteFile(w.file, []byte("archive"), 0o600); err != nil {
		t.Fatal(err)
	}
	return &handoverImport{w, &StackHandover{}}
}

func (w *handoverImport) run(ctx context.Context) (Result, error) {
	in, _ := json.Marshal(StackImportInput{Identity: w.pass})
	res, err := w.runner.Apply(ctx, ActionStackImport, []string{w.file, w.folder, strings.Repeat("ab", 32), StackImportHandover}, in)
	b := fmt.Append(nil, res, err, w.live.String())
	files, _ := filepath.Glob(filepath.Join(w.root, "host", "journal", "*"))
	for _, f := range files {
		data, _ := os.ReadFile(f)
		b = append(b, data...)
	}
	if bytes.Contains(b, []byte(w.pass)) {
		w.t.Error("the private key is in the result, the journal or the output")
	}
	return res, err
}

func TestTheImportOfAHandoverIsTheImportByHandWithItsKey(t *testing.T) {
	w := newHandoverImport(t)
	res, err := w.run(WithStackHandover(context.Background(), w.h))
	if err != nil || res.Entry.Result != ResultApplied || w.h.Stuck {
		t.Fatalf("%+v, %v", res, err)
	}
	if !strings.HasSuffix(res.Entry.Commands[0], StackImportHandover+" < '<key of the handover>'") && !strings.HasSuffix(res.Entry.Commands[0], StackImportHandover+" < <key of the handover>") {
		t.Errorf("command = %s", res.Entry.Commands[0])
	}
	if s := res.Entry.Sentence; strings.Contains(s, "passphrase") || strings.Contains(s, "old host stay as they are") || !strings.Contains(s, "starts the stack again") {
		t.Errorf("sentence = %s", s)
	}
}

func TestAFailedImportOfAHandoverSaysWhetherTheStackIsGone(t *testing.T) {
	for _, stuck := range []bool{false, true} {
		w := newHandoverImport(t)
		w.fail, w.stuck = "start", stuck
		res, err := w.run(WithStackHandover(context.Background(), w.h))
		if err != nil || res.Entry.Result != ResultFailed || w.h.Stuck != stuck {
			t.Errorf("stuck %v: %+v, %v, %+v", stuck, res, err, w.h)
		}
		if !stuck {
			w.nothingLeft()
		}
	}
}
