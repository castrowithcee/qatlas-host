package securitystore

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestProgramsAndTracesDoNotMarkEachOtherGone(t *testing.T) {
	ctx, now := context.Background(), time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)
	s, err := Open(filepath.Join(t.TempDir(), File))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	trace := Trace{Key: "unit", Kind: "unit", Path: "/etc/systemd/system/a.service", Unexplained: true}
	program := ChangedProgram{Path: "/usr/bin/a", Package: "a", SHA256: "1"}
	syncTrace := func() {
		t.Helper()
		if _, err := s.SyncTraces(ctx, now, []Trace{trace}, func(string) bool { return false }, false); err != nil {
			t.Fatal(err)
		}
	}
	syncTrace()
	added, err := s.SyncPrograms(ctx, now, []ChangedProgram{program}, true)
	if err != nil || len(added) != 1 || added[0].Target != "a" {
		t.Fatalf("added = %+v, %v", added, err)
	}
	syncTrace()
	// A comparison that did not get through says nothing about what it does not list.
	if _, err := s.SyncPrograms(ctx, now, nil, false); err != nil {
		t.Fatal(err)
	}
	traces, _ := s.OpenTraceFindings(ctx)
	programs, _ := s.OpenProgramFindings(ctx)
	if len(traces) != 1 || traces[0].Gone || len(programs) != 1 || programs[0].Gone {
		t.Fatalf("traces %+v, programs %+v", traces, programs)
	}
	if err := s.AcceptTrace(ctx, programs[0].ID, now); err != nil {
		t.Fatal(err)
	}
	program.SHA256 = "2"
	if added, err := s.SyncPrograms(ctx, now, []ChangedProgram{program}, true); err != nil || len(added) != 1 {
		t.Fatalf("changed again = %+v, %v", added, err)
	}
}
