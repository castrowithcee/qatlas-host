package stacksize

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

func TestStoreKeepsTheLastMeasurementOfEachStack(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if all, err := s.All(); err != nil || len(all) != 0 {
		t.Fatalf("empty store: %v, %v", all, err)
	}
	for _, m := range []control.StackSize{{Stack: "one", Free: ptr(5)}, {Stack: "two"}, {Stack: "one", Low: true}} {
		if err := s.Put(m, nil); err != nil {
			t.Fatal(err)
		}
	}
	all, err := s.All()
	if err != nil || len(all) != 2 || !all["one"].Low || all["one"].Free != nil {
		t.Fatalf("all = %+v, %v", all, err)
	}
	if err := s.Put(control.StackSize{Stack: "three"}, []string{"one", "three"}); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.All(); len(all) != 2 || all["two"].Stack != "" {
		t.Fatalf("after prune: %+v", all)
	}
}

func ptr(n int64) *int64 { return &n }

func TestUnknownFormatNumberIsRefusedAndKept(t *testing.T) {
	for name, doc := range formatnumtest.Cases("schema", fileSchema, `"stacks":{}`) {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, fileName)
			formatnumtest.Seed(t, path, doc)
			s, err := OpenStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.All()
			formatnumtest.Refused(t, err, path)
			err = s.Put(control.StackSize{Stack: "one"}, nil)
			formatnumtest.Refused(t, err, path)
			formatnumtest.Unchanged(t, path, doc)
		})
	}
}

func TestWrittenFileCarriesItsFormatNumber(t *testing.T) {
	dir := t.TempDir()
	s, _ := OpenStore(dir)
	if err := s.Put(control.StackSize{Stack: "one"}, nil); err != nil {
		t.Fatal(err)
	}
	data := readFile(t, filepath.Join(dir, fileName))
	if !strings.Contains(data, `"schema": 1`) {
		t.Fatalf("file = %s", data)
	}
}

func TestServiceMeasuresAndGetsOneAtATime(t *testing.T) {
	st := newStack(t)
	store, _ := OpenStore(t.TempDir())
	m := &Measurer{BackupDir: t.TempDir(), Free: fixedFree(1 << 20)}
	svc := New(m, store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	svc.Stacks = func() []stacks.Stack { return []stacks.Stack{st} }
	got, err := svc.Measure(context.Background(), st)
	if err != nil || got.Data == nil || got.Data.Bytes != 1300 {
		t.Fatalf("measure = %+v, %v", got, err)
	}
	list, err := svc.Get("")
	if err != nil || len(list) != 1 || list[0].Stack != "demo-stack" {
		t.Fatalf("get = %+v, %v", list, err)
	}
	if list, _ := svc.Get("other-stack"); len(list) != 0 {
		t.Fatalf("get of another stack = %+v", list)
	}
	// A canceled caller does not wait for a running measurement.
	svc.sem <- struct{}{}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := svc.Measure(ctx, st); err == nil {
		t.Fatal("measure ran in parallel")
	}
}

func TestWarnOnlyWithBackupAndLowSpace(t *testing.T) {
	st := newStack(t)
	store, _ := OpenStore(t.TempDir())
	m := &Measurer{BackupDir: t.TempDir(), Free: fixedFree(100), Backups: backups(backupOf(5000))}
	svc := New(m, store, nil)
	w := svc.Warn(context.Background(), st, true)
	if !strings.Contains(w, "100 B free") || !strings.Contains(w, "4.9 KiB") {
		t.Fatalf("warning = %q", w)
	}
	if w := svc.Warn(context.Background(), st, false); w != "" {
		t.Fatalf("no backup follows, warning = %q", w)
	}
	if list, _ := svc.Get(""); len(list) != 1 {
		t.Fatal("the run's measurement is stored even without a backup")
	}
	m.Free = fixedFree(1 << 20)
	if w := svc.Warn(context.Background(), st, true); w != "" {
		t.Fatalf("enough space, warning = %q", w)
	}
	var none *Service
	if w := none.Warn(context.Background(), st, true); w != "" {
		t.Fatalf("nil service warned: %q", w)
	}
}
