package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/docker"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/failurehistory"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// DefaultDockerSocket is the socket of the container engine unless the configuration names another.
const DefaultDockerSocket = compose.DefaultDockerSocket

const (
	// metricsWorkers bounds the readings in flight; each one takes about two seconds at the engine.
	metricsWorkers = 8
	// metricsBudget bounds the whole reading phase of one list.
	metricsBudget = time.Minute
	// envelopeReserve is left of control.MaxStacksResponseBytes for the frame around the result.
	envelopeReserve = 4 << 10
)

// Docker is the part of the container engine client the service uses; *docker.Client implements it.
type Docker interface {
	List(ctx context.Context) ([]docker.Container, error)
	Inspect(ctx context.Context, ref string) (docker.Details, error)
	Stats(ctx context.Context, ref string) (docker.Stats, error)
	Start(ctx context.Context, ref string) error
	Stop(ctx context.Context, ref string, grace time.Duration) error
	Restart(ctx context.Context, ref string, grace time.Duration) error
	WaitHealthy(ctx context.Context, refs []string, opts docker.WaitOptions) ([]docker.WaitResult, error)
	Logs(ctx context.Context, ref string, opts docker.LogOptions) (LogReader, error)
}

type containerService struct {
	docker Docker
	// stackDirs returns the folder of every stack of the bound repository by name; empty without a binding.
	stackDirs func() map[string]string
	now       func() time.Time
	log       *slog.Logger
	eng       *sourceSet
	// engine is the id of the container engine this service serves.
	engine string
	// wait bounds how long a start or restart waits for the container to be ready.
	wait       time.Duration
	recentDirs dirsMemo
	// secrets redacts stack secret values that Compose interpolated into container text.
	secrets *secretBook
	// dumps makes the dumps of the databases in the containers.
	dumps *dumpService
	// history counts the restarts by qhost; nil without a runtime database.
	history *failurehistory.Store
	// oneShots reads which services of an own stack are one-shots; nil without a deployer that can.
	oneShots oneShotReader
	once     oneShotCache
}

// text prepares free text of a container for an answer: every registered secret is redacted, then control
// characters masked.
func (s *containerService) text(v string) string { return maskControl(s.secrets.all.Apply(v)) }

// ident prepares an identity field (name, image, project, path, network) for an answer: masked, never
// redacted, because a secret that equals a name must not falsify it or reveal itself through it.
func (s *containerService) ident(v string) string { return maskControl(v) }

// idents applies ident to every element.
func (s *containerService) idents(v []string) []string {
	out := make([]string, len(v))
	for i, e := range v {
		out[i] = s.ident(e)
	}
	return out
}

// freeText returns the redaction of free text of one container: the secrets of its own stack for a container
// of that stack (found by its Compose project), all registered secrets for any other.
func (s *containerService) freeText(kind, project string) func(string) string {
	if kind != control.ContainerKindOwn {
		return s.text
	}
	return func(v string) string { return maskControl(s.secrets.apply(project, v)) }
}

// labelEnvFiles is the Compose label with the env files of a project, as absolute paths separated by commas.
const labelEnvFiles = "com.docker.compose.project.environment_file"

// labelList splits a Compose label that holds a comma-separated list; empty entries are dropped.
func labelList(v string) []string {
	var out []string
	for _, f := range strings.Split(v, ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// registerContainerCommands registers the commands on the containers of the engine and the dumps of their databases.
func registerContainerCommands(r *control.Registry, repo *repoService, eng *sourceSet, secrets *secretBook, d Docker, cfg Config, moves *moveCheck, log *slog.Logger) (*containerService, error) {
	engine, wait := cfg.Engine, cfg.ContainerWait
	if wait <= 0 {
		wait = containerReadyWait
	}
	if engine == "" {
		engine = control.EngineSystem
	}
	s := &containerService{docker: d, now: time.Now, log: log, eng: eng, engine: engine, wait: wait, stackDirs: func() map[string]string {
		// Secrets of every stack are known before an answer is redacted, also those never deployed since start.
		return repo.stackDirs(log, secrets.register)
	}, secrets: secrets}
	s.oneShots, _ = cfg.Deployer.(oneShotReader)
	for name, h := range map[string]control.Command{
		control.ContainerListCommand: reading(s.handleList), control.ContainerGetCommand: reading(s.handleGet),
		control.ContainerLogsCommand:    reading(s.handleLogs),
		control.ContainerStartCommand:   changing(s.action("start")),
		control.ContainerStopCommand:    changing(s.action("stop")),
		control.ContainerRestartCommand: changing(s.action("restart")),
	} {
		if err := r.Register(name, h); err != nil {
			return nil, err
		}
	}
	if err := registerCheckSuggest(r, eng, d, engine); err != nil {
		return nil, err
	}
	if err := registerDumpCommand(r, s, cfg, moves); err != nil {
		return nil, err
	}
	return s, registerStackImportCommands(r, s.dumps, repo, moves, cfg)
}

// stackDirs maps the names of the stacks that own their name to their folders; onStack sees every stack of
// every source. Without a source or a readable working copy it is empty, so nothing counts as own: the
// narrower reading. A working copy that cannot be read contributes nothing. It takes no lock.
func (s *repoService) stackDirs(log *slog.Logger, onStack func(stacks.Stack)) map[string]string {
	srcs := s.set.sources()
	if len(srcs) == 0 {
		return nil
	}
	r := s.set.resolve()
	if r.readable < len(srcs) {
		log.Warn("a stack folder cannot be read; none of its containers counts as own")
	}
	for _, ref := range r.all {
		if onStack != nil {
			onStack(ref.st)
		}
	}
	dirs := make(map[string]string, len(r.owned))
	for _, ref := range r.owned {
		if abs, err := filepath.Abs(ref.st.Dir); err == nil && ref.st.Dir != "" {
			dirs[ref.st.Name] = abs
		}
	}
	return dirs
}

// dockerAnswer maps a failure of the engine to a fixed answer. The kit's messages carry no engine data, but the
// answer stays fixed text anyway.
func (s *containerService) dockerAnswer(err error) error {
	var de *docker.Error
	if !errors.As(err, &de) {
		return err
	}
	switch de.Code {
	case output.CodeUnreachable:
		s.log.Warn("container engine unreachable")
		return control.NewError(control.CodeDockerUnreachable, "the container engine is not reachable")
	case output.CodePermission:
		s.log.Warn("container engine refused access")
		return control.NewError(control.CodeDockerPermission, "the service may not use the container engine")
	case output.CodeTimeout:
		s.log.Warn("container engine timed out")
		return control.NewError(control.CodeDockerTimeout, "the container engine did not answer in time")
	case output.CodeNotFound:
		return control.NewError(control.CodeNotFound, "no such container")
	case output.CodeInvalidRequest:
		return control.NewError(control.CodeInvalid, "the container name is not valid")
	}
	return err
}

// classify decides the kind of a container by its Compose project and working directory (raw label values).
func classify(project, workingDir string, own map[string]string) (kind string, conflict bool) {
	if project == "" {
		return control.ContainerKindSingle, false
	}
	dir, ok := own[project]
	switch {
	case !ok:
		return control.ContainerKindForeign, false
	case workingDir != "" && filepath.Clean(workingDir) == filepath.Clean(dir):
		return control.ContainerKindOwn, false
	}
	return control.ContainerKindForeign, true
}

var stateRank = map[string]int{
	control.ContainerUnhealthy: 5, control.ContainerRestarting: 4, control.ContainerStopped: 3,
	control.ContainerStarting: 2, control.ContainerRunning: 1, control.ContainerOK: 0,
}

func stateOf(c docker.Container) string {
	running := c.State == "running"
	switch {
	case running && c.Health == "unhealthy":
		return control.ContainerUnhealthy
	case c.State == "restarting":
		return control.ContainerRestarting
	case !running:
		return control.ContainerStopped
	case c.Health == "starting":
		return control.ContainerStarting
	case c.Health == "":
		return control.ContainerRunning
	}
	return control.ContainerOK
}

// summary maps a container to its answer. The name is identity like the image: never redacted, also for a
// container of an own stack whose name Compose interpolated from a secret.
func (s *containerService) summary(c docker.Container) control.ContainerSummary {
	var up int64
	if c.State == "running" && !c.StartedAt.IsZero() {
		up = max(0, int64(s.now().Sub(c.StartedAt)/time.Second))
	}
	return control.ContainerSummary{
		Name: s.ident(c.Name), Image: s.ident(c.Image), State: stateOf(c), EngineState: s.ident(c.State),
		Health: s.ident(c.Health), UptimeSeconds: up, Restarts: c.RestartCount,
	}
}

func (s *containerService) handleList(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.ContainerListArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	all, err := s.docker.List(ctx)
	if err != nil {
		return nil, s.dockerAnswer(err)
	}
	own := s.stackDirs()
	projects, loose := docker.Group(all)

	type entry struct {
		g    control.ContainerGroup
		refs []docker.Container
	}
	finished := s.finished(ctx, all, own)
	var entries []entry
	for _, p := range projects {
		kind, conflict := classify(p.Name, p.WorkingDir, own)
		g := control.ContainerGroup{Kind: kind, Engine: s.engine, Name: s.ident(p.Name), Conflict: conflict}
		if kind == control.ContainerKindForeign {
			g.WorkingDir = s.ident(p.WorkingDir)
			for _, f := range p.ConfigFiles {
				g.ConfigFiles = append(g.ConfigFiles, s.ident(f))
			}
			for _, c := range p.Containers {
				if files := labelList(c.Labels[labelEnvFiles]); files != nil {
					g.EnvFiles = s.idents(files)
					break
				}
			}
		}
		entries = append(entries, entry{g, p.Containers})
	}
	for _, c := range loose {
		entries = append(entries, entry{control.ContainerGroup{Kind: control.ContainerKindSingle, Engine: s.engine, Name: s.ident(c.Name)},
			[]docker.Container{c}})
	}
	rank := map[string]int{control.ContainerKindOwn: 0, control.ContainerKindForeign: 1, control.ContainerKindSingle: 2}
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i].g, entries[j].g
		if rank[a.Kind] != rank[b.Kind] {
			return rank[a.Kind] < rank[b.Kind]
		}
		return a.Name < b.Name
	})

	readings, incomplete := map[string]docker.Stats(nil), false
	if a.Metrics {
		readings, incomplete = s.readMetrics(ctx, all)
	}
	res := control.ContainerListResult{Groups: make([]control.ContainerGroup, 0, len(entries)), MetricsIncomplete: incomplete}
	for _, e := range entries {
		res.Groups = append(res.Groups, s.sumGroup(e.g, e.refs, readings, finished))
	}
	s.countRestarts(ctx, res.Groups)
	return res, fitAnswer(res, "the container list is too large for one answer; ask without metrics or for a single container")
}

// sumGroup fills g with its containers and what follows from them. A finished one does not count for the state of
// the group, which is finished only when all are and nobody stopped the stack.
func (s *containerService) sumGroup(g control.ContainerGroup, refs []docker.Container, readings map[string]docker.Stats, finished map[string]bool) control.ContainerGroup {
	worst, shortest := control.ContainerOK, int64(-1)
	var sum control.ContainerMetrics
	measured, done := false, 0
	for _, c := range refs {
		cs := s.summary(c)
		if finished[c.ID] {
			cs.State = control.ContainerFinished
			done++
		}
		if st, ok := readings[c.ID]; ok {
			cs.Metrics = &control.ContainerMetrics{CPUPercent: st.CPUPercent, MemoryUsed: st.MemoryUsed, MemoryLimit: st.MemoryLimit}
			sum.CPUPercent += st.CPUPercent
			sum.MemoryUsed += st.MemoryUsed
			measured = true
		}
		if stateRank[cs.State] > stateRank[worst] {
			worst = cs.State
		}
		if c.State == "running" && (shortest < 0 || cs.UptimeSeconds < shortest) {
			shortest = cs.UptimeSeconds
		}
		g.Restarts += cs.Restarts
		g.Containers = append(g.Containers, cs)
	}
	if done > 0 && done == len(refs) {
		worst = control.ContainerFinished
		if g.Kind == control.ContainerKindOwn && s.stoppedStack(refs[0].Labels[projectLabel]) {
			worst = control.ContainerStopped
		}
	}
	g.State = worst
	g.UptimeSeconds = max(0, shortest)
	if measured {
		g.Metrics = &sum
	}
	return g
}

// readMetrics reads the running containers with bounded parallelism. A container whose reading fails has no
// entry; incomplete reports that.
func (s *containerService) readMetrics(ctx context.Context, all []docker.Container) (map[string]docker.Stats, bool) {
	ctx, cancel := context.WithTimeout(ctx, metricsBudget)
	defer cancel()
	var (
		mu         sync.Mutex
		wg         sync.WaitGroup
		out        = map[string]docker.Stats{}
		incomplete bool
		sem        = make(chan struct{}, metricsWorkers)
	)
	for _, c := range all {
		if c.State != "running" {
			continue
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			mu.Lock()
			incomplete = true
			mu.Unlock()
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			st, err := s.docker.Stats(ctx, c.ID)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				incomplete = true
				return
			}
			out[c.ID] = st
		}()
	}
	wg.Wait()
	return out, incomplete
}

func (s *containerService) handleGet(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.ContainerGetArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if a.Name == "" {
		return nil, control.NewError(control.CodeBadRequest, "a container name is required")
	}
	d, err := s.docker.Inspect(ctx, a.Name)
	if err != nil {
		return nil, s.dockerAnswer(err)
	}
	project, dir := d.Labels["com.docker.compose.project"], d.Labels["com.docker.compose.project.working_dir"]
	kind, conflict := classify(project, dir, s.recentDirs.get(s.stackDirs))
	res := control.ContainerDetail{
		ContainerSummary: s.inspectedSummary(ctx, d.Container), ID: s.ident(d.ID), Engine: s.engine, Kind: kind, Project: s.ident(project), Conflict: conflict,
		Ports: []control.ContainerPort{}, Mounts: []control.ContainerMount{}, Networks: []control.ContainerNetwork{},
		Labels: map[string]string{}, EnvNames: []string{},
	}
	if kind == control.ContainerKindForeign {
		res.WorkingDir = s.ident(dir)
		res.ConfigFiles = s.idents(labelList(d.Labels["com.docker.compose.project.config_files"]))
		res.EnvFiles = s.idents(labelList(d.Labels[labelEnvFiles]))
	}
	res.HealthCheck = s.healthDetail(d.HealthCheck, kind, project, a.Reveal)
	for _, p := range d.Ports {
		res.Ports = append(res.Ports, control.ContainerPort{PrivatePort: p.PrivatePort, PublicPort: p.PublicPort,
			Protocol: s.ident(p.Protocol), HostIP: s.ident(p.HostIP)})
	}
	for _, m := range d.Mounts {
		res.Mounts = append(res.Mounts, control.ContainerMount{Type: s.ident(m.Type), Name: s.ident(m.Name),
			Source: s.ident(m.Source), Destination: s.ident(m.Destination), ReadOnly: m.ReadOnly})
	}
	for _, n := range d.Networks {
		res.Networks = append(res.Networks, control.ContainerNetwork{Name: s.ident(n.Name), IPAddress: s.ident(n.IPAddress)})
	}
	if counts := s.qhostRestarts(ctx); counts != nil {
		n := 0
		if kind == control.ContainerKindOwn {
			n = counts[failurehistory.Container{Stack: res.Project, Name: res.Name}]
		}
		res.QhostRestarts = &n
	}
	value := s.freeText(kind, project)
	for k, v := range d.Labels {
		res.Labels[s.ident(k)] = value(v)
	}
	for _, n := range d.EnvNames {
		res.EnvNames = append(res.EnvNames, s.ident(n))
	}
	res.Traefik = s.traefikCommand(ctx, d, value)
	return res, fitAnswer(res, "the container details are too large for one answer")
}

// maskControl replaces every rune that is not printable (control characters, line breaks, tabs, C1, format
// controls, invalid UTF-8) with U+FFFD. Everything else stays: no truncation and no folding of spaces, so a
// name or path still matches what the engine holds.
func maskControl(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return unicode.ReplacementChar
	}, s)
}

// fitAnswer refuses an answer that would not fit one frame, instead of letting anything be cut.
func fitAnswer(v any, message string) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(b) > control.MaxStacksResponseBytes-envelopeReserve {
		return control.NewError(control.CodeTooLarge, message)
	}
	return nil
}
