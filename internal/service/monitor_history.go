package service

import (
	"context"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/failurehistory"
)

// historyWait bounds one access to the history, so a blocked database does not hold up the monitor.
const historyWait = 5 * time.Second

// failedContainers are the containers that failed during one open failure of a stack, so each is recorded once.
type failedContainers struct {
	since time.Time
	names map[string]bool
}

// noteFailed records the containers that fail in this reading and did not fail before during the failure f. After
// a start of the service those of a failure that is already open are taken as recorded.
func (m *containerMonitor) noteFailed(now time.Time, stack string, f engine.Failure, cs []docker.Container, failed []string) {
	if m.History == nil {
		return
	}
	seen, known := m.failedIn[stack]
	if !known || !seen.since.Equal(f.Since) {
		seen = failedContainers{since: f.Since, names: map[string]bool{}}
		m.failedIn[stack] = seen
		known = f.Since.Equal(now)
	}
	var fresh []string
	for _, n := range namesOf(cs, failed) {
		if known && !seen.names[n] {
			fresh = append(fresh, n)
		}
		seen.names[n] = true
	}
	if m.store("failure", stack, fresh, func(ctx context.Context) error { return m.History.AddFailures(ctx, now, stack, fresh) }) {
		m.Bundler.failed(now, stack, f.Since, fresh)
	}
}

// noteRestarted records the containers a repair attempt restarted.
func (m *containerMonitor) noteRestarted(a repairAttempt) {
	if m.History != nil {
		m.store("restart", a.stack, a.names, func(ctx context.Context) error {
			return m.History.AddRestarts(ctx, a.rec.Last, a.stack, a.names)
		})
	}
}

// store writes to the history and tells whether something was stored.
func (m *containerMonitor) store(what, stack string, names []string, write func(context.Context) error) bool {
	if len(names) == 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), historyWait)
	defer cancel()
	if err := write(ctx); err != nil {
		m.Log.Warn("container monitor cannot store its history", "stack", stack, "what", what, "error", err)
		return false
	}
	return true
}

// cover sets what the attempt reaches: every container of the stack, and the names of those it restarts.
func (a *repairAttempt) cover(cs []docker.Container) {
	for _, c := range cs {
		a.all = append(a.all, c.ID)
	}
	a.names = namesOf(cs, a.containers)
	if len(a.containers) == 0 {
		a.names = namesOf(cs, a.all)
	}
}

func repairHalted(r *engine.Repair) bool { return r != nil && r.Halted != nil }

func namesOf(cs []docker.Container, ids []string) (names []string) {
	for _, c := range cs {
		if slices.Contains(ids, c.ID) {
			names = append(names, c.Name)
		}
	}
	return names
}

// countRestarts adds the restarts by qhost of the last control.QhostRestartsDays days to the groups. Without the
// runtime database they stay unknown.
func (s *containerService) countRestarts(ctx context.Context, groups []control.ContainerGroup) {
	counts := s.qhostRestarts(ctx)
	if counts == nil {
		return
	}
	for i := range groups {
		g, sum := &groups[i], 0
		for j := range g.Containers {
			n := 0
			if g.Kind == control.ContainerKindOwn {
				n = counts[failurehistory.Container{Stack: g.Name, Name: g.Containers[j].Name}]
			}
			g.Containers[j].QhostRestarts = &n
			sum += n
		}
		g.QhostRestarts = &sum
	}
}

// qhostRestarts returns the restarts by qhost per container, named as in an answer; nil when they are not known.
func (s *containerService) qhostRestarts(ctx context.Context) map[failurehistory.Container]int {
	if s.history == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, historyWait)
	defer cancel()
	counts, err := s.history.Restarts(ctx, s.now().AddDate(0, 0, -control.QhostRestartsDays))
	if err != nil {
		s.log.Warn("the restarts by qhost cannot be read", "error", err)
		return nil
	}
	out := make(map[failurehistory.Container]int, len(counts))
	for c, n := range counts {
		out[failurehistory.Container{Stack: s.ident(c.Stack), Name: s.ident(c.Name)}] += n
	}
	return out
}
