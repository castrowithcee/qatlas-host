package doctor

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

const (
	testJournal = "/var/lib/qhost-host/journal"
	testEntryID = "20240101T000000.000000Z-abcdef"
)

// journal builds a healthy journal below the root of the fixture with one entry, written by the journal itself.
func (f *fixture) journal() string {
	f.t.Helper()
	f.dir("/var/lib/qhost-host", 0o700)
	f.dir("/var/lib/qhost-host/transitions", 0o700)
	f.dir(testJournal, 0o700)
	j, err := hostchange.OpenJournal(filepath.Join(f.root, testJournal), os.Getuid())
	if err != nil {
		f.t.Fatal(err)
	}
	if err := j.Write(hostchange.Entry{ID: testEntryID, Result: hostchange.ResultApplied}); err != nil {
		f.t.Fatal(err)
	}
	return filepath.Join(f.root, testJournal, testEntryID+".json")
}

// journalFindings are the findings of the check of the journal.
func (f *fixture) journalFindings() []kit.Finding {
	var out []kit.Finding
	for _, x := range f.run().Findings {
		if strings.HasPrefix(x.ID, "host-journal") && x.Severity != kit.SeverityOK {
			out = append(out, x)
		}
	}
	return out
}

// chmodRunner makes the chmod of a repair for real and leaves the chown, since the files already belong to the
// user of the test.
func chmodRunner(_ context.Context, name string, args ...string) error {
	if name != "chmod" {
		return nil
	}
	mode, err := strconv.ParseUint(args[0], 8, 32)
	if err != nil {
		return err
	}
	return os.Chmod(args[1], os.FileMode(mode))
}

func TestHostJournalHealthyOrMissingHasNoFinding(t *testing.T) {
	f := newFixture(t)
	if got := f.journalFindings(); len(got) != 0 {
		t.Errorf("missing journal: %+v", got)
	}
	f.journal()
	if got := f.journalFindings(); len(got) != 0 {
		t.Errorf("healthy journal: %+v", got)
	}
	// A parent open to reads but closed to writes is what the journal accepts.
	f.dir("/var/lib/qhost-host", 0o755)
	if got := f.journalFindings(); len(got) != 0 {
		t.Errorf("parent 0755: %+v", got)
	}
}

func TestHostJournalRepairMakesAHostChangePossible(t *testing.T) {
	f := newFixture(t)
	f.env.Run = chmodRunner
	entry := f.journal()
	f.dir("/var/lib/qhost-host", 0o777)
	f.dir("/var/lib/qhost-host/transitions", 0o755)
	f.dir(testJournal, 0o755)
	if err := os.Chmod(entry, 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(f.root, testJournal)
	if _, err := hostchange.OpenJournal(dir, os.Getuid()); err == nil {
		t.Fatal("the journal opens before the repair")
	}
	got := f.journalFindings()
	if len(got) != 4 {
		t.Fatalf("findings %+v", got)
	}
	for _, x := range got {
		if x.Repair == nil || !x.Repair.NeedsRoot {
			t.Fatalf("finding %s has no root repair", x.ID)
		}
		if err := x.Repair.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.journalFindings(); len(got) != 0 {
		t.Errorf("after the repair: %+v", got)
	}
	j, err := hostchange.OpenJournal(dir, os.Getuid())
	if err != nil {
		t.Fatalf("a host change cannot open the repaired journal: %v", err)
	}
	if _, err := j.Get(testEntryID); err != nil {
		t.Errorf("the entry is refused after the repair: %v", err)
	}
	if err := j.Write(hostchange.Entry{ID: "20240102T000000.000000Z-abcdef", Result: hostchange.ResultApplied}); err != nil {
		t.Errorf("a host change cannot write: %v", err)
	}
}

func TestHostJournalRepairOfAWrongOwnerChownsWithoutFollowingLinks(t *testing.T) {
	f := newFixture(t)
	f.journal()
	var c calls
	f.env.Run = c.run
	f.env.LookupUser = func(string) (uint32, error) { return uint32(os.Getuid()) + 1, nil }
	got := f.journalFindings()
	if len(got) != 4 {
		t.Fatalf("findings %+v", got)
	}
	var entry kit.Finding
	for _, x := range got {
		if strings.Contains(x.Subject, testEntryID) {
			entry = x
		}
	}
	if entry.Repair == nil || !strings.Contains(entry.Cause, "owner is uid") {
		t.Fatalf("entry finding %+v", entry)
	}
	if err := entry.Repair.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(c) != 2 || !strings.HasPrefix(c[0], "chown -h root ") || !strings.HasPrefix(c[1], "chmod 0600 ") {
		t.Errorf("commands %v", c)
	}
}

func TestHostJournalLinkIsReportedNotFollowed(t *testing.T) {
	f := newFixture(t)
	entry := f.journal()
	target := filepath.Join(f.root, "elsewhere.json")
	if err := os.WriteFile(target, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(entry); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, entry); err != nil {
		t.Fatal(err)
	}
	var c calls
	f.env.Run = c.run
	got := f.journalFindings()
	if len(got) != 1 || got[0].Repair != nil || !strings.Contains(got[0].Cause, "symbolic link") {
		t.Fatalf("findings %+v", got)
	}

	// A link in place of the folder is neither repaired nor read: the entries behind it are not examined.
	f = newFixture(t)
	f.journal()
	real := filepath.Join(f.root, "otherjournal")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, testEntryID+".json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(f.root, testJournal)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, dir); err != nil {
		t.Fatal(err)
	}
	got = f.journalFindings()
	if len(got) != 1 || got[0].Repair != nil || got[0].ID != "host-journal.journal" {
		t.Fatalf("findings %+v", got)
	}
	if len(c) != 0 {
		t.Errorf("commands %v", c)
	}
}

func TestHostJournalReadsOnlyTheNewestEntries(t *testing.T) {
	f := newFixture(t)
	f.journal()
	dir := filepath.Join(f.root, testJournal)
	for i := 0; i < hostchange.MaxEntries+5; i++ {
		id := "2025" + "0101T000000." + strconv.Itoa(100000+i) + "Z-abcdef"
		if err := os.WriteFile(filepath.Join(dir, id+".json"), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Every entry is open to others, but only as many as the journal holds are examined.
	if got := f.journalFindings(); len(got) != hostchange.MaxEntries {
		t.Errorf("%d findings, want %d", len(got), hostchange.MaxEntries)
	}
}

func TestHostJournalWithoutRootIsUnchecked(t *testing.T) {
	f := newFixture(t)
	f.journal()
	f.root0 = false
	f.want("host-journal", kit.SeverityUnchecked)
}
