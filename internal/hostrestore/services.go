package hostrestore

import (
	"context"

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
	list := make([]hostchange.RestoreCheck, len(found))
	for i, c := range found {
		notes := c.Notes
		if c.Here && c.Group != hostchange.ServiceGroupPackaged {
			notes = append([]string{"here already"}, notes...)
		}
		list[i] = hostchange.RestoreCheck{ID: c.Path, Name: c.Path, Kind: c.Group, Problem: c.Problem, Off: c.Off, Notes: notes}
	}
	return Checks(list), nil
}
