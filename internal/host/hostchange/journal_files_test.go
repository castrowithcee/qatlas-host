package hostchange

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// filesStart is when the first of the two changes of filesJournal began.
var filesStart = time.Date(2030, 1, 2, 3, 0, 0, 0, time.UTC)

// filesJournal is a journal with a short change and one that installs packages. marked is a file whose content it keeps as a
// mark only, contentSum the checksum of the other files.
func filesJournal(t *testing.T) (dir, marked, contentSum string) {
	t.Helper()
	dir, marked, contentSum = filepath.Join(t.TempDir(), "state", "journal"), filepath.Join(t.TempDir(), "secret"), sha256Hex([]byte("content"))
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	j, err := OpenJournal(dir, os.Getuid())
	must(err)
	must(os.WriteFile(marked, []byte("pw"), 0o600))
	key, err := j.contentKey(true)
	must(err)
	mark, err := newMark(key, marked, bytes.NewReader([]byte("pw")), 2, 0)
	must(err)
	add := func(id string, from time.Time, state any, commands ...string) {
		t.Helper()
		data, err := json.Marshal(state)
		must(err)
		must(j.Write(Entry{ID: id, Time: from, EndedAt: from.Add(time.Minute), Previous: data, Commands: commands}))
	}
	add("20300102T030000.000000Z-000001", filesStart, map[string]any{"nested": []any{
		fileState{Path: "/etc/a", After: &fileResult{Exists: true, SHA256: contentSum, Meta: &fileMeta{Mode: 0o644}}},
		fileState{Path: "/etc/gone", After: &fileResult{}},
		fileState{Path: marked, After: &fileResult{Exists: true}, Mark: mark}}}, "useradd demo")
	add("20300102T040000.000000Z-000002", filesStart.Add(time.Hour), treeManifest{Path: "/etc/tree", Dev: 1, Entries: []manifestEntry{{Rel: "x", Kind: kindFile, SHA256: contentSum}}},
		"apt-get install demo", "systemctl enable demo", builtinPrefix+"file-restore /etc/named")
	return dir, marked, contentSum
}

func TestTheJournalTellsWhichFilesQhostLeft(t *testing.T) {
	dir, marked, sum := filesJournal(t)
	start := filesStart
	changes, err := ReadFileChanges(dir, os.Getuid(), start.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	first, second, later := start.Add(time.Second), start.Add(time.Hour+time.Second), start.Add(2*time.Hour)
	file := func(sum string, at time.Time) FileNow {
		return FileNow{Exists: true, SHA256: sum, Mode: 0o644, Changed: at}
	}
	for name, c := range map[string]struct {
		path string
		now  FileNow
		want bool
	}{
		"the recorded content":                   {"/etc/a", file(sum, later), true},
		"another content, even at the time":      {"/etc/a", file("other", first), false},
		"other rights":                           {"/etc/a", FileNow{Exists: true, SHA256: sum, Mode: 0o666, Changed: first}, false},
		"removed after qhost wrote it":           {"/etc/a", FileNow{Changed: first}, false},
		"removed by qhost":                       {"/etc/gone", FileNow{Changed: later}, true},
		"back after qhost removed it":            {"/etc/gone", file(sum, first), false},
		"a content the journal does not tell":    {marked, file("any", later), true},
		"a copied file":                          {"/etc/tree/x", file(sum, later), true},
		"a copied file with another content":     {"/etc/tree/x", file("other", second), false},
		"a file that a short change wrote":       {"/etc/other", file("any", first), true},
		"the same file, touched since":           {"/etc/other", file("any", later), false},
		"a file beside a change with packages":   {"/etc/other", file("any", second), false},
		"a file named by a change with packages": {"/etc/named", file("any", second), true},
		"a longer name":                          {"/etc/named2", file("any", second), false},
		"what a tool of the change writes":       {"/etc/systemd/system/demo.service", file("any", second), true},
	} {
		if got := changes.Explain(c.path, c.now); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	if err := os.WriteFile(marked, []byte("by hand"), 0o600); err != nil {
		t.Fatal(err)
	}
	if changes.Explain(marked, file("any", first)) {
		t.Error("a secret file changed by hand is explained")
	}
}

func TestAChangeFromBeforeAndNoJournalExplainNothing(t *testing.T) {
	dir, _, sum := filesJournal(t)
	now := FileNow{Exists: true, SHA256: sum, Mode: 0o644, Changed: filesStart}
	if none, err := ReadFileChanges(dir, os.Getuid(), filesStart.Add(2*time.Hour)); err != nil || none.Explain("/etc/a", now) {
		t.Errorf("a change from before counts: %v", err)
	}
	if none, err := ReadFileChanges(filepath.Join(dir, "none"), os.Getuid(), filesStart); err != nil || none.Explain("/etc/a", now) {
		t.Errorf("without a journal: %v", err)
	}
}

func TestJournalStateSaysThatAChangeRuns(t *testing.T) {
	f := newFixture(t, false)
	unlock, err := f.journal.Lock()
	if err != nil {
		t.Fatal(err)
	}
	if running, _, err := JournalState(f.dir, os.Getuid()); !running || err != nil {
		t.Errorf("running %v, %v", running, err)
	}
	unlock()
	_, before, _ := JournalState(f.dir, os.Getuid())
	past := time.Unix(1, 0)
	if err := os.Chtimes(f.dir, past, past); err != nil {
		t.Fatal(err)
	}
	if _, err := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil); err != nil {
		t.Fatal(err)
	}
	if running, after, err := JournalState(f.dir, os.Getuid()); running || err != nil || after.Before(before) {
		t.Errorf("running %v, changed %v, before %v, %v", running, after, before, err)
	}
	if running, at, err := JournalState(filepath.Join(f.dir, "none"), os.Getuid()); running || err != nil || !at.IsZero() {
		t.Errorf("without a journal: %v, %v, %v", running, at, err)
	}
}
