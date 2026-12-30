package compose

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// completed is the depends_on condition of a service that waits for another one to end with exit code 0.
const completed = "service_completed_successfully"

// OneShots holds the services whose container is finished once it exits with code 0, such as a migration. The value
// says whether another service waits for that.
type OneShots map[string]bool

// Awaited returns the services that the container with this depends_on label waits for to complete. The label is
// data of any project: only entries of the exact form service:condition:restart count.
func Awaited(label string) []string {
	var out []string
	for _, entry := range strings.Split(label, ",") {
		if f := strings.Split(entry, ":"); len(f) == 3 && f[0] != "" && f[1] == completed {
			out = append(out, f[0])
		}
	}
	return out
}

// OneShots reads the one-shot services of the stack, see Executor.OneShots.
func (d *Deployer) OneShots(ctx context.Context, st stacks.Stack, log Logger) (OneShots, error) {
	return d.Exec.OneShots(ctx, st, log)
}

// OneShots reads the one-shot services of the stack from its rendered compose configuration.
func (x *Executor) OneShots(ctx context.Context, st stacks.Stack, log Logger) (OneShots, error) {
	raw, err := x.renderConfig(ctx, st, log)
	if err != nil {
		return nil, err
	}
	return parseOneShots(raw)
}

// parseOneShots finds the services that set a restart policy which leaves a container with exit code 0 off, and those
// another service waits for to complete. A service without a policy is not one: a permanent service that ends silently
// looks the same.
func parseOneShots(config []byte) (OneShots, error) {
	var cfg struct {
		Services map[string]struct {
			Restart string `json:"restart"`
			Deploy  struct {
				RestartPolicy struct {
					Condition string `json:"condition"`
				} `json:"restart_policy"`
			} `json:"deploy"`
			DependsOn map[string]struct {
				Condition string `json:"condition"`
			} `json:"depends_on"`
		} `json:"services"`
	}
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil, errors.New("docker compose config: unexpected output")
	}
	once := OneShots{}
	for name, s := range cfg.Services {
		policy, _, _ := strings.Cut(s.Restart, ":") // on-failure may carry a maximum
		condition := s.Deploy.RestartPolicy.Condition
		if policy == "no" || policy == "on-failure" || condition == "none" || condition == "on-failure" {
			once[name] = once[name] // keeps true from a service read before
		}
		for dep, on := range s.DependsOn {
			if on.Condition == completed {
				once[dep] = true
			}
		}
	}
	return once, nil
}

// exitedClean reports whether the container ended with exit code 0; whether that is its plan only OneShots tells.
func (c Container) exitedClean() bool { return c.State == "exited" && c.ExitCode == 0 }

// oneShotsOnce returns a reader that asks for the one-shot services on its first call only. A configuration that cannot
// be read names none.
func (x *Executor) oneShotsOnce(ctx context.Context, st stacks.Stack, log Logger) func() OneShots {
	return sync.OnceValue(func() OneShots {
		once, err := x.OneShots(ctx, st, log)
		if err != nil {
			log.Printf("containers: whether an exited one is finished cannot be told: %v", err)
		}
		return once
	})
}

// markOneShots marks the containers of cs that are finished and those another service still waits for. A running service
// with only a restart policy stays unmarked, as a permanent one may set on-failure too. It calls once only when a
// container ended with exit code 0 or waits for another one.
func markOneShots(cs []Container, once func() OneShots) {
	waits := slices.ContainsFunc(cs, func(c Container) bool { return strings.Contains(c.Labels, completed) })
	for i, c := range cs {
		switch {
		case c.exitedClean():
			_, cs[i].finished = once()[c.Service]
		case waits && c.State == "running":
			cs[i].working = once()[c.Service]
		}
	}
}
