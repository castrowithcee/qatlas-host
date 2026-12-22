package doctor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/hookservice"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
)

// hookService is the unit of the webhook receiver.
const hookService = ownunits.Hook

// asideName is the free name next to file that the file gets when it is set aside. It is chosen once, so the plan
// shows the name the repair uses; a name taken in the meantime makes the repair fail, never replace.
func (e Env) asideName(file string) string {
	now := time.Now
	if e.Now != nil {
		now = e.Now
	}
	stamp := now().UTC().Format("20060102T150405Z")
	name := hostchange.AsideName(file, stamp)
	for i := 1; i < 100; i++ {
		if _, err := os.Lstat(filepath.Join(e.Root, name)); err != nil {
			break
		}
		name = hostchange.AsideName(file, fmt.Sprintf("%s-%d", stamp, i))
	}
	return name
}

// asideRepair sets a stored file that this version refuses aside next to itself and restarts the service that
// reads it (the receiver for its own configuration file). An empty service means that nothing keeps the file open. It is offered only when the code of the command can
// make the change, which journals it for 'host undo'.
func (e Env) asideRepair(file, service string) *kit.Repair {
	if e.SetAside == nil {
		return nil
	}
	name := e.asideName(file)
	if file == hookservice.DefaultConfigPath {
		service = hookService
	}
	aside := "qhost host apply " + hostchange.ActionStateAside + " " + file + " " + name
	if service == "" {
		return &kit.Repair{Summary: "Move the file " + file + " aside to " + name + "; the file is kept and 'qhost host undo' moves it back",
			Display: []string{aside}, NeedsRoot: true, Run: func(ctx context.Context) error { return e.SetAside(ctx, file, name) }}
	}
	return &kit.Repair{
		Summary: "Move the file " + file + " aside to " + name + " and restart " + service + ", which then starts afresh; " +
			"the file is kept and 'qhost host undo' moves it back",
		Display:   []string{aside, "systemctl restart " + service},
		NeedsRoot: true,
		Run: func(ctx context.Context) error {
			if err := e.waitNoRun(ctx, service); err != nil {
				return err
			}
			if err := e.SetAside(ctx, file, name); err != nil {
				return err
			}
			return e.runner()(ctx, "systemctl", "restart", service)
		},
	}
}
