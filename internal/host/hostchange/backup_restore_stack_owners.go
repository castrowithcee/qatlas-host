package hostchange

import (
	"context"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/oldaccounts"
)

// The data of a stack belongs to the numbers its containers run with. restic brings every number back as it was, but
// borg looks up the name of an owner on this host, which moves the data of a container away from it when an account of
// that name has another number here. A snapshot of another host is therefore extracted by number; one of this host
// comes back as before.

// fromAnotherHost reports a source whose machine-id is known and not the one of this host.
func fromAnotherHost(ctx context.Context, files func(context.Context) (originFiles, error)) (bool, error) {
	f, err := files(ctx)
	if err != nil {
		return false, err
	}
	old, err := f.machineID(ctx)
	here := machineIDOf(hostMachineID)
	return err == nil && old != "" && here != "" && old != here, err
}

// movedAccountsNote names the accounts and groups of the snapshot that have another number here, empty without one. The
// data of the stack keeps the old number, which a container started by it needs.
func movedAccountsNote(target, snapshot string) string {
	n, err := RestoredNumbers(target, snapshot)
	if err != nil {
		return "" // the accounts were not restored from this snapshot
	}
	var moved []string
	for _, list := range []struct {
		what    string
		numbers []oldaccounts.Number
	}{{"user", n.Users}, {"group", n.Groups}} {
		for _, x := range list.numbers {
			if x.New > 0 && x.New != x.Old {
				moved = append(moved, fmt.Sprintf("%s %s (%d there, %d here)", list.what, x.Name, x.Old, x.New))
			}
		}
	}
	if len(moved) == 0 {
		return ""
	}
	return "the data of the stack keeps the numbers of its owners, since its containers run with them; if it had files of " +
		strings.Join(moved[:min(len(moved), maxNamedConflicts)], ", ") + ", that account does not own them here"
}
