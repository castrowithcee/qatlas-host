package filecheck

import (
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
)

func TestAStoreOfAnotherFormatIsRefusedAndLeftAlone(t *testing.T) {
	w := newWorld(t)
	w.expect()
	s := store{w.Dir}
	known, err := s.readKnown()
	w.check(err)
	w.check(s.writeKnown(known))
	plain := func(name string) string {
		data, err := os.ReadFile(filepath.Join(w.Dir, name))
		w.check(err)
		return string(data)
	}
	f, err := os.Open(filepath.Join(w.Dir, "known.json.gz"))
	w.check(err)
	z, err := gzip.NewReader(f)
	w.check(err)
	unpacked, err := io.ReadAll(z)
	w.check(err)
	for name, c := range map[string]struct {
		text  string
		write func(p, text string) error
		read  func() error
	}{
		"result.json":   {plain("result.json"), plainFile, func() error { _, _, err := Read(filepath.Join(w.Dir, "result.json"), w.now); return err }},
		"open.json":     {plain("open.json"), plainFile, func() error { _, err := s.readOpen(); return err }},
		"known.json.gz": {string(unpacked), writeGzip, func() error { _, err := s.readKnown(); return err }},
	} {
		if err := c.read(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, format := range []string{`"format":2`, `"other":1`} {
			p := filepath.Join(w.Dir, name)
			w.check(c.write(p, strings.Replace(c.text, `"format":1`, format, 1)))
			before := plain(name)
			if err := c.read(); !errors.As(err, new(*formatnum.Error)) {
				t.Errorf("%s with %s: %v", name, format, err)
			}
			if plain(name) != before {
				t.Errorf("%s with %s was changed", name, format)
			}
		}
		w.check(c.write(filepath.Join(w.Dir, name), c.text))
	}
}

func plainFile(p, text string) error { return os.WriteFile(p, []byte(text), 0o600) }

func TestADamagedStateIsNamedAndNotReplaced(t *testing.T) {
	w := newWorld(t)
	w.expect()
	w.check(os.WriteFile(filepath.Join(w.Dir, "known.json.gz"), []byte("x"), 0o600))
	if err := w.Run(context.Background()); err == nil || w.result().Reason != ReasonState {
		t.Errorf("%v, %+v", err, w.result())
	}
	w.check(os.WriteFile(filepath.Join(w.Dir, "aide.db"), []byte("@@begin_db\n"), 0o600))
	if _, err := Accept(w.Dir, "f1", os.Getgid()); !errors.Is(err, ErrNoChange) {
		t.Error(err)
	}
}

func TestTheResultIsForeignData(t *testing.T) {
	p := filepath.Join(t.TempDir(), "result.json")
	at := time.Date(2030, 1, 2, 3, 0, 0, 0, time.UTC)
	good := `{"format":1,"started":"2030-01-02T03:00:00Z","outcome":"started","compared":0,"explained":0,"unread":0,"open":1,"groups":[{"id":1,"folder":"/etc","kind":"new","count":1,"new":1,"last_file":1,"since":"2030-01-02T03:00:00Z","files":[{"id":2,"path":"/etc/a","since":"2030-01-02T03:00:00Z"}]}]}`
	for text, ok := range map[string]bool{
		good: true,
		strings.Replace(good, "/etc/a", `/etc/a\u001b[31m`, 1):                  false,
		strings.Replace(good, `"kind":"new"`, `"kind":"x"`, 1):                  false,
		strings.Replace(good, `"outcome":"started"`, `"outcome":"complete"`, 1): false,
		strings.Replace(good, `"open":1`, `"open":1,"more":1`, 1):               false,
	} {
		if err := plainFile(p, text); err != nil {
			t.Fatal(err)
		}
		if _, _, err := Read(p, at); (err == nil) != ok {
			t.Errorf("%s: %v", text, err)
		}
	}
	if err := plainFile(p, good); err != nil {
		t.Fatal(err)
	}
	if r, _, err := Read(p, at.Add(MaxRun+time.Second)); err != nil || r.Outcome != Failed || r.Reason != ReasonStopped {
		t.Errorf("a run that nobody saw end: %+v, %v", r, err)
	}
}

func TestTheUnitsAreThoseOfQhost(t *testing.T) {
	if !ownunits.Is(ServiceUnit) || !strings.Contains(Timer("Mon *-*-* 07:00:00"), "\nOnCalendar=Mon *-*-* 07:00:00\n") {
		t.Errorf("%s, %s", ServiceUnit, Timer("x"))
	}
}
