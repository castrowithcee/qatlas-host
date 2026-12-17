package stackimport

import (
	"errors"
	"io/fs"
	"os"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// BlockSystemPath is the code of the block for a system path of the stack that this host lacks.
const BlockSystemPath = "system-path-missing"

// statHost looks at a path of this host; a test replaces it.
var statHost = os.Stat

// systemPaths blocks the import when a system path of the fixed list that the stack mounts is not on this host, as Docker
// would make an empty folder there. A mount that leads elsewhere through a link of the stack folder is not one of them.
func (p *Preview) systemPaths() {
	var missing []string
	for _, m := range p.Mounts {
		if m.Target != "" || !stacks.SystemPath(m.Path) {
			continue
		}
		switch _, err := statHost(m.Path); {
		case err == nil:
		case errors.Is(err, fs.ErrNotExist):
			missing = append(missing, m.Service+": "+m.Path)
		default:
			p.NotChecked = append(p.NotChecked, control.StackMoveUnchecked{What: "system-paths", Reason: "nobody can tell whether " + m.Path + " exists: " + err.Error(), Blocker: true})
		}
	}
	if len(missing) > 0 {
		p.block(BlockSystemPath, "a system path that the stack mounts is not on this host, and Docker would make an empty folder there",
			"Make the path on this host, or remove the mount on the old host and export the stack again.", missing...)
	}
}
