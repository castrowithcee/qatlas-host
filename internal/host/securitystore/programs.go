package securitystore

import (
	"context"
	"time"
)

// kindProgram is the kind of a trace of a program whose content is not the one its package brought. They share the table
// of the traces and so the IDs and AcceptTrace; the key holds the checksum, so another content is another finding.
const kindProgram = "program"

// ChangedProgram is one program that differs from its package, as the daily comparison saw it.
type ChangedProgram struct {
	Path, Package, SHA256 string
}

// SyncPrograms stores what a comparison found and returns the new findings, their Target being the package. A known one
// that is not in the list is marked gone only when all says that the comparison looked at every program.
func (s *Store) SyncPrograms(ctx context.Context, now time.Time, found []ChangedProgram, all bool) ([]TraceFinding, error) {
	seen := make([]Trace, 0, len(found))
	for _, p := range found {
		seen = append(seen, Trace{Key: kindProgram + "\x00" + p.Path + "\x00" + p.SHA256, Kind: kindProgram, Path: p.Path,
			Target: p.Package, Unexplained: true})
	}
	return s.sync(ctx, now, true, seen, func(string) bool { return !all }, false)
}

// OpenProgramFindings returns the programs that differ from their packages and that nobody accepted, newest first.
func (s *Store) OpenProgramFindings(ctx context.Context) ([]TraceFinding, error) {
	return s.openFindings(ctx, true)
}
