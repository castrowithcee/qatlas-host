package compose

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// stateFormat prints only values the engine itself sets, as scalars: no log, no healthcheck output.
const stateFormat = `{"state":{{json .State.Status}},"exit":{{.State.ExitCode}},"oom":{{.State.OOMKilled}},` +
	`"restarts":{{.RestartCount}},"health":{{if .State.Health}}{{json .State.Health.Status}}{{else}}""{{end}}}`

// finding reads the state of a container that is not ready from Docker. A failed read is a log line and
// leaves the container out. The caller has checked c.ID.
func (x *Executor) finding(ctx context.Context, log Logger, c Container) (engine.ContainerFinding, bool) {
	cmd := Command{Name: dockerProgram, Args: []string{"container", "inspect", "--format", stateFormat, c.ID}, Env: x.Env, MaxOutput: 4 << 10}
	res, err := x.Do(ctx, log, cmd, diagnoseCall, "docker container")
	if err != nil {
		log.Printf("diagnosis: the state cannot be read: %v", err)
		return engine.ContainerFinding{}, false
	}
	var v struct {
		State, Health  string
		Exit, Restarts int
		OOM            bool
	}
	if err := json.Unmarshal(res.Output, &v); err != nil {
		log.Printf("diagnosis: the state cannot be read: unexpected output")
		return engine.ContainerFinding{}, false
	}
	name := c.Service
	if name == "" {
		name = c.Name
	}
	return engine.ContainerFinding{Service: name, State: v.State, Health: v.Health, ExitCode: v.Exit, OOMKilled: v.OOM, Restarts: v.Restarts}, true
}
