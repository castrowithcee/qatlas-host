package deploylog

import (
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/auditlog"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// appendReleased writes an entry as a release before the caller fields wrote it.
func appendReleased(t *testing.T, dir string) {
	t.Helper()
	old, err := kit.New(kit.Options[releasedEntry]{
		Dir: dir, LockName: lockName, RetentionDays: RetentionDays, TornLine: kit.TornLineDocument,
		Validate: func(e releasedEntry) error { return formatnum.Check("released", "format", e.Format, EntryFormat) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := old.Append(releasedEntry{Format: EntryFormat, Command: "status", Result: ResultSuccess, Origin: control.OriginCLI}); err != nil {
		t.Fatal(err)
	}
}

func TestAnEntryWithoutCallerReadsAndTheChainStaysIntact(t *testing.T) {
	dir := t.TempDir()
	appendReleased(t, dir)
	logger, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	no := false
	caller := control.Caller{SudoUID: 1000, Terminal: &no, Agent: true}
	if err := logger.Append(Fields{ClientUID: 0, Command: "stack.restart", Origin: control.OriginCLI, Caller: caller}); err != nil {
		t.Fatal(err)
	}
	if line := string(dayBytes(t, dir)); !strings.Contains(line, `"sudo_uid":1000,"terminal":false,"agent":true`) {
		t.Fatalf("the line lacks the claims: %s", line)
	}
	got, err := Read(dir, Query{Limit: 10})
	if err != nil || len(got.Records) != 2 {
		t.Fatalf("read = %+v, %v", got, err)
	}
	if c := got.Records[1].Entry.Caller; c.SudoUID != 0 || c.Terminal != nil || c.Agent {
		t.Errorf("old entry = %+v", c)
	}
	if c := got.Records[0].Entry.Caller; c.SudoUID != 1000 || c.Terminal == nil || *c.Terminal || !c.Agent {
		t.Errorf("new entry = %+v", c)
	}
	if rep, err := Verify(dir); err != nil || rep.Broken {
		t.Fatalf("verify = %+v, %v", rep, err)
	}
}
