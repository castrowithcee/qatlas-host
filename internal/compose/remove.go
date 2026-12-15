package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/appnet"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const (
	projectLabel    = "com.docker.compose.project"
	workingDirLabel = "com.docker.compose.project.working_dir"
)

// ProjectContainer is a container of a Compose project, with the folder Compose started it from.
type ProjectContainer struct{ ID, Name, Project, WorkingDir string }

// ProjectObject is a volume or network Compose made for a project. Users are the containers of others that use it.
type ProjectObject struct {
	Name  string
	Users []string
}

// ProjectParts is what the engine has of one Compose project, found by the labels Compose sets, so it needs none of
// the compose files. Elsewhere are containers of another project that run from the folder of this one, or of this
// project that run from another folder.
type ProjectParts struct {
	Containers, Elsewhere []ProjectContainer
	Volumes, Networks     []ProjectObject
}

// engineCall is a docker call that depends on no folder, which may be gone already.
func (x *Executor) engineCall(args ...string) Command {
	return Command{Name: dockerProgram, Args: args, Dir: "/", Env: x.Env}
}

// ProjectParts lists what the engine has of project, whose folder is dir.
func (d *Deployer) ProjectParts(ctx context.Context, project, dir string, log Logger) (ProjectParts, error) {
	var out ProjectParts
	if !projectName.MatchString(project) {
		return out, fmt.Errorf("%q is not a valid Compose project name", project)
	}
	x := d.Exec
	byProject, err := x.projectContainers(ctx, log, "label="+projectLabel+"="+project)
	if err != nil {
		return out, err
	}
	byFolder, err := x.projectContainers(ctx, log, "label="+workingDirLabel+"="+dir)
	if err != nil {
		return out, err
	}
	var own []string
	for _, c := range byProject {
		if c.Project == project && c.WorkingDir == dir {
			out.Containers, own = append(out.Containers, c), append(own, c.ID)
			continue
		}
		out.Elsewhere = append(out.Elsewhere, c)
	}
	for _, c := range byFolder {
		if c.Project != project {
			out.Elsewhere = append(out.Elsewhere, c)
		}
	}
	if out.Volumes, err = x.projectObjects(ctx, log, "volume", project, own); err != nil {
		return out, err
	}
	out.Networks, err = x.projectObjects(ctx, log, "network", project, own)
	return out, err
}

func (x *Executor) projectContainers(ctx context.Context, log Logger, filter string) ([]ProjectContainer, error) {
	c := x.engineCall("ps", "-a", "--no-trunc", "--filter", filter, "--format",
		"{{.ID}}\t{{.Names}}\t{{.Label \""+projectLabel+"\"}}\t{{.Label \""+workingDirLabel+"\"}}")
	lines, err := x.stdoutLines(ctx, log, c, "docker ps")
	if err != nil {
		return nil, err
	}
	var out []ProjectContainer
	for _, line := range lines {
		f := strings.Split(line, "\t")
		if len(f) != 4 || f[0] == "" {
			return nil, errors.New("docker ps: unexpected output")
		}
		name, _, _ := strings.Cut(f[1], ",")
		out = append(out, ProjectContainer{ID: f[0], Name: name, Project: f[2], WorkingDir: f[3]})
	}
	slices.SortFunc(out, func(a, b ProjectContainer) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// stdoutLines runs a listing and returns its lines. It takes standard output alone: a warning of docker between the
// names would otherwise pass for one.
func (x *Executor) stdoutLines(ctx context.Context, log Logger, c Command, name string) ([]string, error) {
	buf := &limitBuffer{limit: maxConfigOutput}
	c.Stdout = buf
	if res, err := x.runNamed(ctx, log, c, orDefault(x.PSTimeout, DefaultPSTimeout), name); err != nil {
		return nil, withFirstLine(err, res.Output)
	}
	if buf.over {
		return nil, errors.New(name + ": the list is too large")
	}
	return strings.FieldsFunc(buf.b.String(), func(r rune) bool { return r == '\n' || r == '\r' }), nil
}

func withFirstLine(err error, out []byte) error {
	if line := firstLine(out); line != "" {
		return fmt.Errorf("%w: %s", err, line)
	}
	return err
}

// projectObjects lists the volumes or networks (kind) Compose made for project with the containers besides own that
// use them, stopped ones included.
func (x *Executor) projectObjects(ctx context.Context, log Logger, kind, project string, own []string) ([]ProjectObject, error) {
	names, err := x.stdoutLines(ctx, log, x.engineCall(kind, "ls", "--filter", "label="+projectLabel+"="+project, "--format", "{{.Name}}"), "docker "+kind+" ls")
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	var out []ProjectObject
	for _, n := range slices.Compact(names) {
		users, err := x.projectContainers(ctx, log, kind+"="+n)
		if err != nil {
			return nil, err
		}
		o := ProjectObject{Name: n}
		for _, u := range users {
			if !slices.Contains(own, u.ID) {
				o.Users = append(o.Users, u.Name)
			}
		}
		out = append(out, o)
	}
	return out, nil
}

// ExternalNames returns the names of the volumes and networks the Compose configuration of st declares external:
// they belong to no stack. Compose resolves them, so a variable in a name is no gap. The configuration holds
// secrets; only these names leave it.
func (d *Deployer) ExternalNames(ctx context.Context, st stacks.Stack, log Logger) (volumes, networks []string, err error) {
	raw, err := d.Exec.renderConfig(ctx, st, log)
	if err != nil {
		return nil, nil, err
	}
	type object struct {
		Name     string `json:"name"`
		External bool   `json:"external"`
	}
	var cfg struct {
		Volumes  map[string]object `json:"volumes"`
		Networks map[string]object `json:"networks"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, nil, errors.New("docker compose config: unexpected output")
	}
	external := func(in map[string]object) []string {
		var out []string
		for key, o := range in {
			if !o.External {
				continue
			}
			if o.Name == "" {
				o.Name = key
			}
			out = append(out, o.Name)
		}
		slices.Sort(out)
		return out
	}
	return external(cfg.Volumes), external(cfg.Networks), nil
}

// removeLimit bounds one docker call of a removal besides the stop, which has the time of every stop.
const removeLimit = 5 * time.Minute

// RemoveContainers stops the containers with their own stop signal and time, because they may still write to folders
// and volumes that stay, and removes them with their anonymous volumes.
func (d *Deployer) RemoveContainers(ctx context.Context, ids []string, log Logger) error {
	if len(ids) == 0 {
		return nil
	}
	if err := d.Exec.remove(ctx, log, orDefault(d.Exec.StopTimeout, DefaultStopTimeout), "stop", ids, "stop"); err != nil {
		log.Printf("the containers are removed without a clean stop: %v", err)
	}
	return d.Exec.remove(ctx, log, removeLimit, "rm", ids, "rm", "-f", "-v")
}

// RemoveVolumes removes the named volumes; docker refuses one a container still uses.
func (d *Deployer) RemoveVolumes(ctx context.Context, names []string, log Logger) error {
	return d.Exec.remove(ctx, log, removeLimit, "volume rm", names, "volume", "rm")
}

// RemoveNetworks removes the networks; docker refuses one a container is still connected to.
func (d *Deployer) RemoveNetworks(ctx context.Context, names []string, log Logger) error {
	return d.Exec.remove(ctx, log, removeLimit, "network rm", names, "network", "rm")
}

func (x *Executor) remove(ctx context.Context, log Logger, limit time.Duration, label string, names []string, words ...string) error {
	if len(names) == 0 {
		return nil
	}
	for _, n := range names {
		if n == "" || strings.HasPrefix(n, "-") {
			return fmt.Errorf("docker %s: %q is not a name", label, n)
		}
	}
	res, err := x.runNamed(ctx, log, x.engineCall(append(words, names...)...), limit, "docker "+label)
	if err != nil {
		return withFirstLine(err, res.Output)
	}
	return nil
}

// HasProxyNetwork tells whether the engine has the network qhost made for the join of the stack to the proxy.
func (d *Deployer) HasProxyNetwork(ctx context.Context, stack string, log Logger) (bool, error) {
	return d.Exec.networkExists(ctx, stacks.Stack{Dir: "/"}, log, appnet.NetworkName(stack), "label="+proxyNetworkLabel+"="+stack)
}
