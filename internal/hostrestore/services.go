package hostrestore

import (
	"context"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/backupcompare"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// CheckServices lists the services and jobs of a snapshot, as hostchange.CheckRestoreServices does.
type CheckServices func(ctx context.Context) ([]hostchange.ServiceCheck, error)

// Services are the entries of the services step. Those that give rights, need the old server to be off or can stop a
// service are left out unless they are chosen; what stays out is listed as unusable.
func Services(ctx context.Context, check CheckServices) ([]Entry, error) {
	found, err := check(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(found))
	for _, c := range found {
		// The ID is the argument of the action, so a name that would need a mask is one that no restore takes.
		id := backupcompare.Mask(c.Path)
		e := Entry{ID: id, Kind: c.Group, Name: id, State: New, Selected: !c.Off}
		notes := c.Notes
		if c.Here && c.Group != hostchange.ServiceGroupPackaged {
			notes = append([]string{"here already"}, notes...)
		}
		if c.Off {
			notes = append([]string{"left out by default: add it with --add " + id}, notes...)
		}
		e.Reason = backupcompare.Mask(strings.Join(notes, "; "))
		if c.Problem != "" || id != c.Path {
			e.State, e.Selected, e.Reason = Unusable, false, c.Problem
			switch {
			case c.Problem == "":
				e.Reason = "its name is too long or not printable"
			case c.Group == hostchange.ServiceGroupInfo:
				// The names are foreign: each word of the list is masked on its own, the list itself is not cut.
				words := strings.Fields(c.Problem)
				for i := range words {
					words[i] = backupcompare.Mask(words[i])
				}
				e.Reason = strings.Join(words, " ")
			}
		}
		out = append(out, e)
	}
	return out, nil
}
