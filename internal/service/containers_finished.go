package service

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const (
	labelDependsOn = "com.docker.compose.depends_on"
	labelOneOff    = "com.docker.compose.oneoff"
	// oneShotTTL bounds how long a reading stands, also a failed one, for changes the key does not show, such as
	// one in an included file.
	oneShotTTL = 5 * time.Minute
)

// oneShotReader reads the one-shot services of a stack; *compose.Deployer implements it.
type oneShotReader interface {
	OneShots(ctx context.Context, st stacks.Stack, log compose.Logger) (compose.OneShots, error)
}

// oneShotCache keeps the last reading of each own stack: only the names of services, nothing else of the
// configuration.
type oneShotCache struct {
	mu      sync.Mutex
	entries map[string]oneShotEntry
}

type oneShotEntry struct {
	key  string
	at   time.Time
	once compose.OneShots
}

// noLog drops what Compose says while it renders a configuration: it can name secret values.
type noLog struct{}

func (noLog) Step(string)           {}
func (noLog) Printf(string, ...any) {}

// inspectedSummary is summary for a container read by Inspect, which carries no exit code: an exited one is looked up
// in the list, together with the containers that wait for it.
func (s *containerService) inspectedSummary(ctx context.Context, c docker.Container) control.ContainerSummary {
	sum := s.summary(c)
	if c.State != "exited" {
		return sum
	}
	all, err := s.docker.List(ctx)
	if err == nil && s.finished(ctx, all, s.stackDirs())[c.ID] {
		sum.State = control.ContainerFinished
	}
	return sum
}

// serviceID names a service of a Compose project.
type serviceID struct{ project, name string }

func serviceIDOf(c docker.Container) serviceID {
	return serviceID{c.Labels[projectLabel], c.Labels[serviceLabel]}
}

// awaitedServices returns the services another service of their project waits for to complete.
func awaitedServices(all []docker.Container) map[serviceID]bool {
	out := map[serviceID]bool{}
	for _, c := range all {
		// A container of "compose run" is not a service that waits.
		if strings.EqualFold(c.Labels[labelOneOff], "true") {
			continue
		}
		for _, name := range compose.Awaited(c.Labels[labelDependsOn]) {
			out[serviceID{c.Labels[projectLabel], name}] = true
		}
	}
	return out
}

// finished returns the IDs of the containers of all that ended with exit code 0 as planned: another service of the
// project waits for that, or, for an own stack, its compose files say the service is a one-shot.
func (s *containerService) finished(ctx context.Context, all []docker.Container, own map[string]string) map[string]bool {
	awaited := awaitedServices(all)
	out, read := map[string]bool{}, map[string]compose.OneShots{}
	for _, c := range all {
		id := serviceIDOf(c)
		if id.project == "" || id.name == "" || !completedOneShot(c) {
			continue
		}
		kind, _ := classify(id.project, c.Labels["com.docker.compose.project.working_dir"], own)
		if kind != control.ContainerKindOwn {
			out[c.ID] = awaited[id]
			continue
		}
		if s.stoppedByHand(id.project, c.ID) {
			continue // a permanent service may end with exit code 0 when it is stopped
		}
		if awaited[id] {
			out[c.ID] = true
			continue
		}
		if _, ok := read[id.project]; !ok {
			read[id.project] = s.readOneShots(ctx, id.project, all)
		}
		_, out[c.ID] = read[id.project][id.name]
	}
	return out
}

// stoppedByHand reports whether somebody stopped the container of an own stack, through qhost or outside of it.
func (s *containerService) stoppedByHand(stack, id string) bool {
	st, ok, err := s.eng.Stack(stack)
	return err == nil && ok && markedStopped(st, id)
}

func markedStopped(st engine.StackState, id string) bool {
	return slices.Contains(st.StoppedContainers, id) || st.Outside != nil &&
		slices.ContainsFunc(st.Outside.Containers, func(c engine.OutsideContainer) bool { return c.ID == id })
}

// stoppedStack reports whether an own stack was stopped, through qhost or outside of it.
func (s *containerService) stoppedStack(stack string) bool {
	st, ok, err := s.eng.Stack(stack)
	return err == nil && ok && (st.Stopped != nil || st.Outside != nil)
}

// readOneShots reads the one-shot services of an own stack, again only when its compose or env files or its
// containers changed or the reading is old. A configuration that cannot be read names none.
func (s *containerService) readOneShots(ctx context.Context, stack string, all []docker.Container) compose.OneShots {
	owned := s.eng.resolve().owned
	i := slices.IndexFunc(owned, func(ref stackRef) bool { return ref.st.Name == stack })
	if i < 0 || s.oneShots == nil {
		return nil
	}
	st := owned[i].st
	in, err := compose.InputsOf(st)
	if err != nil {
		return nil
	}
	var key strings.Builder
	for _, f := range append(in.ComposeFiles, in.EnvFiles...) {
		if info, err := os.Stat(f); err == nil {
			fmt.Fprintf(&key, "%s %d %d\n", f, info.Size(), info.ModTime().UnixNano())
		}
	}
	// A rollout that changes a service creates its container anew. List returns them in a fixed order.
	for _, c := range all {
		if c.Labels[projectLabel] == st.Name {
			key.WriteString(c.ID + "\n")
		}
	}
	s.once.mu.Lock()
	e, ok := s.once.entries[st.Name]
	s.once.mu.Unlock()
	if ok && e.key == key.String() && s.now().Sub(e.at) < oneShotTTL {
		return e.once
	}
	once, err := s.oneShots.OneShots(ctx, st, noLog{})
	if ctx.Err() != nil {
		return once // a request that ended says nothing about the configuration
	}
	if err != nil {
		// The error is not logged: it can carry text of Compose.
		s.log.Warn("whether an exited container is finished cannot be told", "stack", st.Name)
		once = nil
	}
	s.once.mu.Lock()
	defer s.once.mu.Unlock()
	if s.once.entries == nil {
		s.once.entries = map[string]oneShotEntry{}
	}
	s.once.entries[st.Name] = oneShotEntry{key: key.String(), at: s.now(), once: once}
	return once
}
