package service

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/failurehistory"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const (
	defaultMonitorInterval = 30 * time.Second
	monitorListTimeout     = 20 * time.Second
	// A restart loop is a restart count that rose by restartRise or more within restartWindow.
	restartWindow = 5 * time.Minute
	restartRise   = 3
	// recoverPolls is how many consecutive clean readings end a failure, so a container that a restart policy
	// brings back for a moment does not report a recovery per cycle.
	recoverPolls = 2
	serviceLabel = "com.docker.compose.service"
	// repairStable is how long a stack runs without a failure before its restarts no longer count.
	repairStable = time.Hour
)

var exitedStatusRe = regexp.MustCompile(`^Exited \((\d+)\)`)

// completedOneShot is a container that exited with code 0, such as an init or migration job: no failure. An
// unparseable status counts as a failure.
func completedOneShot(c docker.Container) bool {
	if c.State != "exited" {
		return false
	}
	m := exitedStatusRe.FindStringSubmatch(c.Status)
	if m == nil {
		return false
	}
	code, err := strconv.Atoi(m[1])
	return err == nil && code == 0
}

// monitorEngine is the part of the engine the monitor uses.
type monitorEngine interface {
	Snapshot() (engine.Snapshot, error)
	RecordMonitor(stack string, failure *engine.Failure, services []string) error
	RecordFailureCause(stack string, f engine.Failure) (bool, error)
	UpdateStoppedContainers(stack string, add, remove []string) error
	RecordOutside(stack string, seen time.Time, o *engine.OutsideStop) (bool, error)
	Repair(ctx context.Context, stack string, rec engine.Repair, restart func(ctx context.Context) error) (bool, error)
	RecordRepair(stack string, rec *engine.Repair) (bool, error)
	RollbackUpdate(ctx context.Context, stack, commit string, f engine.Failure) (engine.RunInfo, error)
	RecordReadiness(stack, run string, r *engine.Readiness) (bool, error)
	// Together stores the records fn makes with one write, see engine.Engine.Together.
	Together(fn func()) error
}

type monitorConfig struct {
	Docker   Docker
	Engine   monitorEngine
	Clock    engine.Clock // nil means the system clock
	Interval time.Duration
	// RepairDelays and UnhealthyAfter: zero values mean the product values, see fillTimingDefaults.
	RepairDelays   [engine.MaxRepairAttempts]time.Duration
	UnhealthyAfter time.Duration
	StackDirs      func() map[string]string
	Hook           func(MonitorEvent)
	Changed        func() // told when a container differs from the last reading; may be nil
	Log            *slog.Logger
	// HTTPChecks returns the HTTP checks of the own stacks by name, nil for no readiness checks; Probe makes one
	// request of a check, nil means compose.Checker.Ready. See readiness.
	HTTPChecks func() map[string]stacks.HTTPCheck
	Probe      func(ctx context.Context, stack string, h stacks.HTTPCheck) bool
	// Rootless says the engine is rootless, where a check with a service reaches only published ports.
	Rootless bool
	// Diagnose reads why a container of a stack failed, with redacted and bounded text; nil for no diagnosis.
	Diagnose func(ctx context.Context, stack string, c docker.Container) (engine.ContainerFinding, error)
	// History keeps the failures and the restarts per container; nil without a runtime database.
	History *failurehistory.Store
	// Bundler is told each recorded failure and the time of each reading; may be nil.
	Bundler *failureBundler
}

type restartSample struct {
	at    time.Time
	count int
}

// containerMonitor reads the containers every interval and tells when an own stack fails or runs again. It
// repairs a failure by at most engine.MaxRepairAttempts restarts, each under the stack's run slot, and halts the
// repair when they do not help. A failure in the observation time of an update gets one restart and then the
// rollback of the update. It holds no engine lock while it talks to Docker. A stack is evaluated only if
// it was deployed, is not stopped, not paused (a failed rollback or 'qhost stack pause' alike) and has no run
// or action active; a failed reading marks nothing. Containers stopped or removed outside qhost are no failure, see
// outside. After each reading it checks the readiness of the stacks with an HTTP check, see readiness.
type containerMonitor struct {
	monitorConfig
	// Per container ID, only for containers evaluated in the last reading.
	unhealthySince map[string]time.Time
	restarts       map[string][]restartSample
	// clean counts the consecutive clean readings of a stack with an open failure.
	clean map[string]int
	// failing is set while the readings fail, so an error streak is logged once.
	failing bool
	// repairErr is the last refusal of a repair attempt per stack, so a lasting one is logged once.
	repairErr map[string]string
	events    monitorEvents
	// seen is when the reading in progress began. known are the containers of the own stacks as last seen, by ID, and
	// missing since when a stack lacks a service.
	seen    time.Time
	known   map[string]knownContainer
	missing map[string]map[string]time.Time
	// cur is the engine state of the reading in progress, for the work that went on during an event.
	cur    engine.Snapshot
	digest containerDigest
	// held are the events of the evaluation in progress, see release.
	holding bool
	held    []heldEvent
	// forget are the stops the evaluation in progress stored, see outside.
	forget []string
	// failedIn are the containers recorded for the failure of a stack, see noteFailed.
	failedIn map[string]failedContainers
}

// repairAttempt is a repair attempt that is due. containers are the IDs to restart, none for the whole stack;
// all are the IDs of the stack's containers, whose timers start afresh after the attempt. With update set the
// attempt is the rollback of that update after failure, and rec is the repair record as it stands.
type repairAttempt struct {
	stack           string
	rec             engine.Repair
	containers, all []string
	names           []string // of the containers the attempt restarts
	update          string
	failure         engine.Failure
}

func newContainerMonitor(cfg monitorConfig) *containerMonitor {
	if cfg.Clock == nil {
		cfg.Clock = realMonitorClock{}
	}
	if cfg.Interval <= 0 {
		cfg.Interval = defaultMonitorInterval
	}
	cfg.fillTimingDefaults()
	if cfg.Hook == nil {
		cfg.Hook = func(MonitorEvent) {}
	}
	return &containerMonitor{monitorConfig: cfg, unhealthySince: map[string]time.Time{},
		restarts: map[string][]restartSample{}, clean: map[string]int{}, repairErr: map[string]string{}, failedIn: map[string]failedContainers{},
		missing: map[string]map[string]time.Time{}}
}

func (m *containerMonitor) streak(err error, what string) {
	if err == nil {
		m.failing = false
		return
	}
	if !m.failing {
		m.Log.Warn("container monitor cannot read "+what+"; retrying every cycle", "error", err)
	}
	m.failing = true
}

// step makes one reading and evaluates it.
func (m *containerMonitor) step(ctx context.Context) {
	m.Bundler.tick(m.Clock.Now())
	dirs := m.StackDirs()
	m.events.setOwn(dirs)
	if len(dirs) == 0 {
		// No binding or an unreadable working copy: nothing is known to be own, so nothing is touched.
		return
	}
	m.seen = m.Clock.Now()
	before, err := m.Engine.Snapshot()
	if err != nil {
		m.streak(err, "the engine state")
		return
	}
	lctx, cancel := context.WithTimeout(ctx, monitorListTimeout)
	all, err := m.Docker.List(lctx)
	cancel()
	if err != nil {
		m.streak(err, "the containers")
		return
	}
	// A run or action that began or ended between the two snapshots may have left the containers mid-change in the reading.
	after, err := m.Engine.Snapshot()
	if err != nil {
		m.streak(err, "the engine state")
		return
	}
	m.streak(nil, "")
	m.cur = after
	m.noteContainers(all)
	busy := busyStacks(before, after)
	m.holding = true
	var due []repairAttempt
	if err := m.Engine.Together(func() { due = m.evaluate(m.Clock.Now(), dirs, after.State.Stacks, busy, all) }); err != nil {
		// Nothing was stored, so nothing is told or done: the next reading finds the same again.
		m.streak(err, "or store the engine state")
		m.holding, m.held, m.forget = false, nil, nil
		return
	}
	for _, id := range m.forget {
		m.events.forgetStop(id)
	}
	m.forget = nil
	m.release(ctx)
	// The attempts run after the evaluation, so a slow restart does not age the reading of the other stacks.
	for _, a := range due {
		m.attempt(ctx, a)
	}
	m.readiness(ctx, dirs)
}

func (m *containerMonitor) evaluate(now time.Time, dirs map[string]string, states map[string]engine.StackState,
	busy map[string]bool, all []docker.Container) []repairAttempt {
	projects, _ := docker.Group(all)
	byStack := map[string][]docker.Container{}
	for _, p := range projects {
		if kind, _ := classify(p.Name, p.WorkingDir, dirs); kind == control.ContainerKindOwn {
			byStack[p.Name] = append(byStack[p.Name], p.Containers...)
		}
	}

	m.remember(byStack)
	oldUnhealthy, oldRestarts := m.unhealthySince, m.restarts
	m.unhealthySince, m.restarts = map[string]time.Time{}, map[string][]restartSample{}

	var due []repairAttempt
	names := make([]string, 0, len(states))
	for n := range states {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		st := states[name]
		if busy[name] {
			// What a run or action leaves behind is a new baseline; the open failure stays as it is.
			delete(m.clean, name)
			delete(m.missing, name)
			if len(st.Services) > 0 {
				m.record(name, st.Failure, nil)
			}
			continue
		}
		stopped := m.stoppedByQhost(name, st, all)
		_, own := dirs[name]
		var out outsideView
		if own && st.Deployed != "" && !st.Removed && st.Stopped == nil {
			out = m.outside(name, st, byStack[name])
			maps.Copy(stopped, out.quiet)
		}
		if !own || st.Deployed == "" || st.Removed || st.Stopped != nil || st.Paused != nil || st.OperatorPause != nil || out.whole() {
			m.rest(name, st)
			continue
		}
		cs := byStack[name]
		if out.covers(st.Failure) {
			// It was stopped on purpose meanwhile: the failure ends without a word.
			if !m.record(name, nil, st.Services) {
				continue
			}
			st.Failure = nil
		}
		kind, container, failed := m.detect(now, cs, stopped, out.any(), st.Failure, oldUnhealthy, oldRestarts)
		open := st.Failure
		switch {
		case kind != "" && st.Failure == nil:
			f := engine.Failure{Kind: kind, Container: container, Since: now.UTC()}
			if !m.record(name, &f, st.Services) {
				continue
			}
			m.opened(now, name, f, cs, failed)
			open = &f
		case kind != "":
			m.clean[name] = 0
			m.noteFailed(now, name, *st.Failure, cs, failed)
		case out.waiting:
			// Whether the stack is stopped on purpose shows later; nothing is a recovery or a new baseline until then.
			delete(m.clean, name)
		case st.Failure != nil:
			m.clean[name]++
			if m.clean[name] >= recoverPolls && m.record(name, nil, st.Services) {
				delete(m.clean, name)
				f := st.Failure
				r := st.Repair
				restarted := r != nil && r.Halted == nil && r.Attempts > 0 && !r.Last.Before(f.Since) && !rolledBack(st, f.Since)
				m.emit(m.cur, MonitorEvent{Stack: name, Kind: f.Kind, Container: f.Container, Recovered: true,
					Restarted: restarted, RepairHalted: repairHalted(r), Since: f.Since, Time: now.UTC()})
				open = nil
			}
		default:
			if svc := m.healthyServices(cs, stopped); svc != nil && !slices.Equal(svc, st.Services) {
				m.record(name, nil, svc)
			}
		}
		switch {
		case kind == engine.FailureMissing:
			m.endAttempts(name, st.Repair)
		case kind != "":
			if a, ok := m.planBeside(now, name, st, out, *open, kind, container, failed); ok {
				a.cover(cs)
				due = append(due, a)
			}
		case open == nil:
			m.settleRepair(now, name, st.Repair)
		}
	}
	return due
}

// planRepair handles the repair of a stack whose reading shows the failure f: it halts the repair once the
// attempts are used up, keeps the time of the next attempt and returns the attempt when it is due. With obs,
// the update under observation, see planObserved.
func (m *containerMonitor) planRepair(now time.Time, name string, cur *engine.Repair, obs *engine.Observation,
	f engine.Failure, kind, container string, failed []string) (repairAttempt, bool) {
	var r engine.Repair
	if cur != nil {
		r = *cur
	}
	if r.Halted != nil {
		return repairAttempt{}, false
	}
	r.StableSince = time.Time{}
	if obs != nil {
		return m.planObserved(now, name, cur, r, *obs, f, failed)
	}
	if r.Attempts >= engine.MaxRepairAttempts {
		r.Next, r.Halted = time.Time{}, &engine.Hold{Since: now.UTC()}
		if m.recordRepair(name, &r) {
			m.emit(m.cur, MonitorEvent{Stack: name, Kind: kind, Container: container, Halted: true, Attempts: r.Attempts,
				Since: f.Since, Time: now.UTC()})
		}
		return repairAttempt{}, false
	}
	next := f.Since.Add(m.RepairDelays[0])
	if r.Attempts > 0 {
		if t := r.Last.Add(m.RepairDelays[r.Attempts]); t.After(next) {
			next = t
		}
	}
	r.Next = next.UTC()
	if cur == nil || !sameRepair(*cur, r) {
		if !m.recordRepair(name, &r) {
			return repairAttempt{}, false
		}
	}
	if now.Before(next) {
		return repairAttempt{}, false
	}
	a := repairAttempt{stack: name, rec: engine.Repair{Attempts: r.Attempts + 1, Last: now.UTC()}}
	if a.rec.Attempts < engine.MaxRepairAttempts {
		a.rec.Next = now.Add(m.RepairDelays[a.rec.Attempts]).UTC()
	}
	if r.Attempts == 0 {
		a.containers = failed
	}
	return a, true
}

// planObserved plans the repair of a failure in the observation time of the update obs: the first attempt
// restarts the failed containers, counted from the start of the failure as always; when the failure lasts
// until a second attempt would be due, or no restart is left, the update is rolled back instead. Restarts made
// before the update do not count here.
func (m *containerMonitor) planObserved(now time.Time, name string, cur *engine.Repair, r engine.Repair,
	obs engine.Observation, f engine.Failure, failed []string) (repairAttempt, bool) {
	restarted := r.Attempts > 0 && !r.Last.Before(obs.Since)
	next := f.Since.Add(m.RepairDelays[0])
	if t := r.Last.Add(m.RepairDelays[1]); restarted && t.After(next) {
		next = t
	}
	r.Next = next.UTC()
	if cur == nil || !sameRepair(*cur, r) {
		if !m.recordRepair(name, &r) {
			return repairAttempt{}, false
		}
	}
	if now.Before(next) {
		return repairAttempt{}, false
	}
	if restarted || r.Attempts >= engine.MaxRepairAttempts {
		return repairAttempt{stack: name, rec: r, update: obs.Commit, failure: f}, true
	}
	return repairAttempt{stack: name, containers: failed, rec: engine.Repair{Attempts: r.Attempts + 1, Last: now.UTC(),
		Next: now.Add(m.RepairDelays[1]).UTC()}}, true
}

// settleRepair handles the repair of a stack without an open failure: no attempt is due, and after
// repairStable without a failure the restarts no longer count.
func (m *containerMonitor) settleRepair(now time.Time, name string, cur *engine.Repair) {
	if cur == nil || cur.Halted != nil {
		return
	}
	r := *cur
	r.Next = time.Time{}
	if r.StableSince.IsZero() {
		r.StableSince = now.UTC()
	}
	if r.Attempts == 0 || now.Sub(r.StableSince) >= repairStable {
		m.recordRepair(name, nil)
		return
	}
	if !sameRepair(r, *cur) {
		m.recordRepair(name, &r)
	}
}

func sameRepair(a, b engine.Repair) bool {
	return a.Attempts == b.Attempts && a.Last.Equal(b.Last) && a.Next.Equal(b.Next) &&
		a.StableSince.Equal(b.StableSince) && (a.Halted == nil) == (b.Halted == nil)
}

// recordRepair stores the repair record of a stack and tells whether it was stored; a failed write is retried
// at the next reading.
func (m *containerMonitor) recordRepair(name string, r *engine.Repair) bool {
	stored, err := m.Engine.RecordRepair(name, r)
	if err != nil {
		m.Log.Warn("container monitor cannot store its record", "stack", name, "error", err)
	}
	return stored
}

// attempt makes one repair attempt. A refusal, such as a busy run slot, leaves it due for the next reading.
func (m *containerMonitor) attempt(ctx context.Context, a repairAttempt) {
	ctx, cancel := context.WithTimeout(ctx, control.StackActionTimeout)
	defer cancel()
	if a.update != "" {
		m.rollback(ctx, a)
		return
	}
	var restart func(ctx context.Context) error
	if len(a.containers) > 0 {
		restart = func(ctx context.Context) error { return m.restartContainers(ctx, a.containers) }
	}
	made, err := m.Engine.Repair(ctx, a.stack, a.rec, restart)
	if made {
		m.noteRestarted(a)
		delete(m.repairErr, a.stack)
		for _, id := range a.all {
			delete(m.unhealthySince, id)
			delete(m.restarts, id)
		}
		what := "stack"
		if restart != nil {
			what = "containers"
		}
		if err != nil {
			m.Log.Warn("repair restart failed", "stack", a.stack, "attempt", a.rec.Attempts, "restarted", what, "error", err)
			return
		}
		m.Log.Info("repair restart made", "stack", a.stack, "attempt", a.rec.Attempts, "restarted", what)
		return
	}
	if err == nil || errors.Is(err, engine.ErrNotRepairable) || errors.Is(err, engine.ErrRunActive) || errors.Is(err, engine.ErrBusy) {
		return
	}
	if msg := err.Error(); m.repairErr[a.stack] != msg {
		m.repairErr[a.stack] = msg
		m.Log.Warn("repair attempt refused; retrying every cycle", "stack", a.stack, "error", err)
	}
}

// rollback starts the rollback of the update under observation. A missing backup halts the repair, since no
// restart is left to try and the rollback cannot succeed; another refusal leaves it due for the next reading.
func (m *containerMonitor) rollback(ctx context.Context, a repairAttempt) {
	info, err := m.Engine.RollbackUpdate(ctx, a.stack, a.update, a.failure)
	switch {
	case err == nil:
		delete(m.repairErr, a.stack)
		for _, id := range a.all {
			delete(m.unhealthySince, id)
			delete(m.restarts, id)
		}
		m.Log.Info("update rollback started after a failure in its observation time", "stack", a.stack,
			"commit", a.update, "run", info.ID, "kind", a.failure.Kind)
		return
	case errors.Is(err, engine.ErrBackupMissing):
		now := m.Clock.Now().UTC()
		r := a.rec
		r.Next, r.Halted = time.Time{}, &engine.Hold{Since: now}
		if m.recordRepair(a.stack, &r) {
			delete(m.repairErr, a.stack)
			m.emit(m.cur, MonitorEvent{Stack: a.stack, Kind: a.failure.Kind, Container: a.failure.Container, Halted: true,
				Attempts: r.Attempts, Cause: notifier.CauseBackupMissing, Error: printable(err.Error()), Since: a.failure.Since, Time: now})
		}
		return
	case errors.Is(err, engine.ErrNoObservation), errors.Is(err, engine.ErrNotRepairable), errors.Is(err, engine.ErrRunActive),
		errors.Is(err, engine.ErrBusy), errors.Is(err, engine.ErrPaused), errors.Is(err, engine.ErrStackStopped):
		return
	}
	if msg := err.Error(); m.repairErr[a.stack] != msg {
		m.repairErr[a.stack] = msg
		m.Log.Warn("update rollback refused; retrying every cycle", "stack", a.stack, "error", err)
	}
}

// restartContainers restarts the containers and waits until they run and are healthy; whether they then stay
// so is for the next readings to tell.
func (m *containerMonitor) restartContainers(ctx context.Context, ids []string) error {
	var errs []error
	for _, id := range ids {
		if err := m.Docker.Restart(ctx, id, control.ContainerDefaultGraceSeconds*time.Second); err != nil {
			errs = append(errs, err)
		}
	}
	if _, err := m.Docker.WaitHealthy(ctx, ids, docker.WaitOptions{Deadline: containerReadyWait}); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// record stores the monitor's view of a stack and tells whether that worked; on a failed write the next
// reading tries again, so no transition is sent twice or lost.
func (m *containerMonitor) record(name string, f *engine.Failure, services []string) bool {
	if err := m.Engine.RecordMonitor(name, f, services); err != nil {
		m.Log.Warn("container monitor cannot store its record", "stack", name, "error", err)
		return false
	}
	return true
}

// healthyServices returns the sorted Compose services of the stack, without completed one-shots, if every container
// that is not stopped on purpose runs and is not unhealthy or starting; nil otherwise.
func (m *containerMonitor) healthyServices(cs []docker.Container, stopped map[string]bool) []string {
	set := map[string]bool{}
	for _, c := range cs {
		if completedOneShot(c) {
			continue // cleaning it up later is no loss
		}
		if !stopped[c.ID] && (c.State != "running" || (c.Health != "" && c.Health != "healthy")) {
			return nil
		}
		if s := serviceOf(c); s != "" {
			set[s] = true
		}
	}
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	if len(out) > engine.MaxMonitorServices {
		return nil
	}
	return out
}

// detect returns the failure of one stack's containers, by priority exited, restart loop, unhealthy, missing;
// empty if none. failed are the IDs of the containers that fail. A stopped container is not judged, and with
// outside, a stop outside qhost, no container at all is no failure. It also carries the per-container timers forward.
func (m *containerMonitor) detect(now time.Time, cs []docker.Container, stopped map[string]bool, outside bool,
	open *engine.Failure, oldUnhealthy map[string]time.Time, oldRestarts map[string][]restartSample) (kind, container string, failed []string) {
	sorted := slices.Clone(cs)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	found := map[string]string{}
	set := func(k, name string) {
		if _, ok := found[k]; !ok {
			found[k] = maskControl(name)
		}
	}
	fail := func(k string, c docker.Container) {
		set(k, c.Name)
		if !slices.Contains(failed, c.ID) {
			failed = append(failed, c.ID)
		}
	}
	for _, c := range sorted {
		if stopped[c.ID] {
			continue
		}
		if (c.State == "exited" || c.State == "dead") && !completedOneShot(c) {
			fail(engine.FailureExited, c)
		}
		samples := oldRestarts[c.ID]
		if n := len(samples); n > 0 && c.RestartCount < samples[n-1].count {
			samples = nil
		}
		samples = slices.DeleteFunc(slices.Clone(samples), func(s restartSample) bool { return now.Sub(s.at) > restartWindow })
		samples = append(samples, restartSample{now, c.RestartCount})
		m.restarts[c.ID] = samples
		if c.RestartCount-samples[0].count >= restartRise {
			fail(engine.FailureRestartLoop, c)
		}
		if m.unhealthy(now, c, open, oldUnhealthy) {
			fail(engine.FailureUnhealthy, c)
		}
	}
	if len(cs) == 0 && !outside {
		set(engine.FailureMissing, "")
	}
	for _, k := range []string{engine.FailureExited, engine.FailureRestartLoop, engine.FailureUnhealthy, engine.FailureMissing} {
		if c, ok := found[k]; ok {
			return k, c, failed
		}
	}
	return "", "", nil
}
