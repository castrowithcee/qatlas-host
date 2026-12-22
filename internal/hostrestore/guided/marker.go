package guided

import (
	"errors"
	"io/fs"
	"os"
	"slices"
)

// DefaultMarker is an empty file that everyone can see and that only says that a guided restore is not finished, so the
// interface can offer it without asking for a password. It lies beside the state of qhost: no restore writes it and no
// regular backup saves it.
const DefaultMarker = "/var/lib/qhost-restore-pending"

// mark writes or removes the marker.
func (g Guide) mark(pending bool) error {
	if g.Marker == "" {
		return nil
	}
	if !pending {
		if err := os.Remove(g.Marker); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	f, err := os.OpenFile(g.Marker, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	// The mode of the file must not depend on the umask of the command.
	return errors.Join(f.Chmod(0o644), f.Close())
}

// pending reports a step that is neither done nor left out.
func (v View) pending() bool {
	return slices.ContainsFunc(v.Steps, func(s StepView) bool { return s.State != Done && s.State != Skipped })
}
