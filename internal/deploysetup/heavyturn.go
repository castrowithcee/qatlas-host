package deploysetup

import (
	"context"
	"fmt"
	"path"

	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
	"github.com/castrowithcee/qatlas-host/packaging"
)

// HeavyTurnUnitName is the template unit that holds a turn in the line of heavy tasks for a service of the system.
var HeavyTurnUnitName = ownunits.Template(ownunits.HeavyTurn)

// HeavyTurnUnitPath is the path of the installed template unit of the turn.
func HeavyTurnUnitPath() string { return path.Join(path.Dir(UnitPath()), HeavyTurnUnitName) }

// HeavyTurnCurrent reports whether the installed template unit of the turn is the embedded one.
func (h Host) HeavyTurnCurrent() bool {
	return !h.differs(HeavyTurnUnitPath(), packaging.HeavyTurnUnit)
}

// RefreshHeavyTurn installs the template unit of the turn, or replaces it where it differs from the embedded one,
// and reloads systemd. The unit runs only when a service of the system wants it, so nothing is restarted.
func (h Host) RefreshHeavyTurn(ctx context.Context) error {
	if h.HeavyTurnCurrent() {
		return nil
	}
	if err := h.write(HeavyTurnUnitPath(), packaging.HeavyTurnUnit); err != nil {
		return fmt.Errorf("write %s: %w", HeavyTurnUnitPath(), err)
	}
	return h.run(ctx, "systemctl", "daemon-reload")
}

// Reload reloads systemd, which takes back what a changed unit file did after the file is restored.
func (h Host) Reload(ctx context.Context) error { return h.run(ctx, "systemctl", "daemon-reload") }
