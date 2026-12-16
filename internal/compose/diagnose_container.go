package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/engine"
)

const (
	failureCalls = 3 * diagnoseCall
	// failureStateBytes holds the healthcheck history of Docker: five outputs of 4 KiB, escaped as JSON.
	failureStateBytes = 256 << 10
)

// failureFormat is stateFormat with the results of the healthcheck, whose output is text of the container.
var failureFormat = strings.TrimSuffix(stateFormat, "}") +
	`,"pid":{{.State.Pid}},"probes":{{if .State.Health}}{{json .State.Health.Log}}{{else}}[]{{end}}}`

// diagnoseContainer reads the state, the last healthcheck results and the last log lines of one container
// without a run log. The text is as the container printed it: the caller redacts and bounds it. Log lines that
// cannot be read are left out, because the state alone already names a cause. stackDir is the folder of its stack.
func (x *Executor) diagnoseContainer(ctx context.Context, id, stackDir string) (engine.ContainerFinding, error) {
	if !containerID.MatchString(id) {
		return engine.ContainerFinding{}, errors.New("the container has no usable id")
	}
	ctx, cancel := context.WithTimeout(ctx, failureCalls)
	defer cancel()
	cmd := Command{Name: dockerProgram, Args: []string{"container", "inspect", "--format", failureFormat, id}, Env: x.Env, MaxOutput: failureStateBytes}
	res, err := x.Do(ctx, quietLog{}, cmd, diagnoseCall, "docker container")
	if err != nil {
		return engine.ContainerFinding{}, err
	}
	var v struct {
		State, Health  string
		Exit, Restarts int
		Pid            int
		OOM            bool
		Probes         []struct {
			ExitCode int
			Output   string
		}
	}
	if err := json.Unmarshal(res.Output, &v); err != nil {
		return engine.ContainerFinding{}, errors.New("docker container inspect: unexpected output")
	}
	f := engine.ContainerFinding{State: v.State, Health: v.Health, ExitCode: v.Exit, OOMKilled: v.OOM, Restarts: v.Restarts}
	f.Resources = x.resources(ctx, v.Pid, id, stackDir)
	for _, p := range v.Probes[max(len(v.Probes)-engine.MaxFindingProbes, 0):] {
		f.Probes = append(f.Probes, engine.HealthProbe{ExitCode: p.ExitCode, Output: p.Output})
	}
	logs := Command{Name: dockerProgram, Args: []string{"logs", "--tail", fmt.Sprint(engine.MaxFindingLines), id}, Env: x.Env}
	if res, err = x.Do(ctx, quietLog{}, logs, diagnoseCall, "docker logs"); err != nil {
		return f, nil
	}
	if text := strings.TrimRight(string(res.Output), "\r\n"); text != "" {
		lines := strings.Split(text, "\n")
		f.Lines = lines[max(len(lines)-engine.MaxFindingLines, 0):]
	}
	return f, nil
}
