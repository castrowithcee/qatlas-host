package hostrestore

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/backupcompare"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// KindData is the kind of an entry of the data step.
const KindData = "data"

// CheckData lists the data of a snapshot, as hostchange.CheckRestoreData does.
type CheckData func(ctx context.Context) ([]hostchange.DataCheck, error)

// Data are the entries of the data step, one for each folder or file right below the data roots. Those of /root are
// left out unless they are chosen.
func Data(ctx context.Context, check CheckData) ([]Entry, error) {
	found, err := check(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(found))
	for _, d := range found {
		// The ID is the argument of the action, so a name that would need a mask is one that no restore takes.
		id := backupcompare.Mask(d.Path)
		e := Entry{ID: id, Kind: KindData, Name: id, State: New, Selected: true, Detail: fmt.Sprintf("%d files, %.1f MB", d.Files, float64(d.Bytes)/1e6)}
		notes := d.Notes
		if d.Here {
			notes = append([]string{"here already: only what is missing is added"}, notes...)
		}
		if path.Dir(d.Path) == "/root" {
			e.Selected = false
			notes = append([]string{"left out by default: add it with --add " + id}, notes...)
		}
		e.Reason = backupcompare.Mask(strings.Join(notes, "; "))
		if d.Problem != "" || id != d.Path {
			e.State, e.Selected, e.Detail, e.Reason = Unusable, false, "", d.Problem
			if d.Problem == "" {
				e.Reason = "its name is too long or not printable"
			}
		}
		out = append(out, e)
	}
	return out, nil
}
