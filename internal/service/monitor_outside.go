package service

import (
	"maps"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// knownContainer is what the readings knew of a container, for the time after its removal. done says it had ended its work.
type knownContainer struct {
	service, name string
	done          bool
}

// outsideView is what a reading found of the containers of a stack that were stopped or removed outside qhost.
type outsideView struct {
	mark *engine.OutsideStop
	// quiet are the containers not judged: those of the mark and those whose stop is not settled yet.
	quiet map[string]bool
	// waiting says there is a stop or a missing service that is not settled yet.
	waiting bool
}

// any tells whether something of the stack is or may be stopped outside qhost.
func (v outsideView) any() bool { return v.mark != nil || v.waiting }

func (v outsideView) whole() bool { return v.mark != nil && v.mark.Whole }

// covers tells whether the failure is about what was stopped or removed.
func (v outsideView) covers(f *engine.Failure) bool {
	if f == nil || v.mark == nil || v.waiting {
		return false
	}
	return v.mark.Whole || f.Kind == engine.FailureMissing || slices.ContainsFunc(v.mark.Containers, func(c engine.OutsideContainer) bool {
		return c.Name == f.Container
	})
}

// serviceOf is the Compose service the container belongs to, empty for a one-off container of 'docker compose run',
// whose end and removal are the normal course.
func serviceOf(c docker.Container) string {
	if c.Labels["com.docker.compose.oneoff"] == "True" {
		return ""
	}
	return c.Labels[serviceLabel]
}

// outside updates the mark of the stops and removals outside qhost of a stack and reports a new one once. A container
// that was removed is taken for wanted also when no event told of it, since a crash removes none; one that only ended
// is not, so the failure monitoring has it.
func (m *containerMonitor) outside(name string, st engine.StackState, cs []docker.Container) outsideView {
	events := m.events.stopsOf(name, m.cur, m.seen)
	v := outsideView{quiet: map[string]bool{}}
	marks := keptMarks(st.Outside, cs, events.started)
	found, settled := m.newStops(name, st, cs, marks, events, &v)
	var added []engine.OutsideContainer
	if v.waiting = v.waiting || !settled; !v.waiting {
		added, marks = found, append(marks, found...)
	}
	v.mark = outsideMark(marks, cs, st.StoppedContainers)
	for _, c := range marks {
		v.quiet[c.ID] = true
	}
	if !sameOutside(v.mark, st.Outside) {
		stored, err := m.Engine.RecordOutside(name, m.seen, v.mark)
		if err != nil {
			m.Log.Warn("container monitor cannot store its record", "stack", name, "error", err)
		}
		if !stored {
			// The next reading tries again; until then neither the old nor the new mark is certain.
			v.mark, v.waiting = st.Outside, true
			return v
		}
	}
	if len(added) > 0 {
		for _, c := range added {
			m.forget = append(m.forget, c.ID)
		}
		m.emit(m.cur, MonitorEvent{Stack: name, Kind: engine.StoppedOutside, Container: onlyName(added), Outside: v.mark,
			Stopped: added, Since: added[0].Since, Time: m.Clock.Now().UTC()})
	}
	return v
}

// keptMarks returns the marked containers that still do not run. One that was started since, or whose service has another container
// now, is monitored again, also when it ended meanwhile.
func keptMarks(o *engine.OutsideStop, cs []docker.Container, started map[string]time.Time) []engine.OutsideContainer {
	if o == nil {
		return nil
	}
	marked := map[string]bool{}
	for _, c := range o.Containers {
		marked[c.ID] = true
	}
	var kept []engine.OutsideContainer
	for _, c := range o.Containers {
		i := slices.IndexFunc(cs, func(x docker.Container) bool { return c.ID != "" && x.ID == c.ID })
		switch {
		case i >= 0:
			if isUp(cs[i]) || started[c.ID].After(c.Since) {
				continue
			}
		case hasOther(cs, c.Service, marked):
			continue
		default:
			c.Removed = true
		}
		kept = append(kept, c)
	}
	return kept
}

// hasOther tells whether the service has a container that is not in ids; without a service any container counts.
func hasOther(cs []docker.Container, service string, ids map[string]bool) bool {
	return slices.ContainsFunc(cs, func(c docker.Container) bool {
		return !ids[c.ID] && (service == "" || serviceOf(c) == service)
	})
}

// newStops finds the containers stopped or removed outside qhost that have no mark yet and notes in v what is not to be
// judged. settled is false until all of them were left alone for outsideGrace, so that one 'docker compose down' is one stop.
func (m *containerMonitor) newStops(name string, st engine.StackState, cs []docker.Container, marks []engine.OutsideContainer,
	events stopView, v *outsideView) (found []engine.OutsideContainer, settled bool) {
	settled = true
	for _, id := range slices.Sorted(maps.Keys(events.records)) {
		r := events.records[id]
		if slices.ContainsFunc(marks, func(c engine.OutsideContainer) bool { return c.ID == id }) {
			continue
		}
		c, stopped := m.stoppedContainer(id, r, cs, events)
		if r.pending(m.seen) {
			v.waiting, v.quiet[id] = true, stopped
		}
		if !stopped || !r.ended {
			continue
		}
		v.quiet[id] = true
		found = append(found, c)
		settled = settled && events.live && m.seen.Sub(r.last) >= outsideGrace
	}
	for _, c := range m.missingServices(name, st, cs, slices.Concat(marks, found)) {
		found = append(found, c)
		settled = settled && m.seen.Sub(c.Since) >= outsideGrace
	}
	slices.SortStableFunc(found, func(a, b engine.OutsideContainer) int { return a.Since.Compare(b.Since) })
	return found, settled
}

// stoppedContainer is the container of the record, unless it still runs, was recreated or cleaned up after its work, or
// another container of its service is left.
func (m *containerMonitor) stoppedContainer(id string, r stopRecord, cs []docker.Container, events stopView) (engine.OutsideContainer, bool) {
	c := engine.OutsideContainer{ID: id, Since: r.last.UTC()}
	if i := slices.IndexFunc(cs, func(c docker.Container) bool { return c.ID == id }); i >= 0 {
		c.Service, c.Name = cs[i].Labels[serviceLabel], maskControl(cs[i].Name)
		if isUp(cs[i]) {
			m.events.settleStop(id, m.seen)
			return c, false
		}
		return c, true
	}
	k := m.known[id]
	c.Service, c.Name, c.Removed = k.service, maskControl(k.name), true
	ended := map[string]bool{}
	for id, r := range events.records {
		ended[id] = r.ended
	}
	if k.done || hasOther(cs, c.Service, ended) {
		m.events.settleStop(id, m.seen)
		return c, false
	}
	return c, true
}

// missingServices are the services last seen running that have no container and are not in known. Since is when a
// reading first missed them.
func (m *containerMonitor) missingServices(name string, st engine.StackState, cs []docker.Container, known []engine.OutsideContainer) []engine.OutsideContainer {
	old := m.missing[name]
	delete(m.missing, name)
	var out []engine.OutsideContainer
	for _, s := range st.Services {
		if hasOther(cs, s, nil) || slices.ContainsFunc(known, func(c engine.OutsideContainer) bool { return c.Service == s }) {
			continue
		}
		since, ok := old[s]
		if !ok {
			since = m.seen
		}
		if m.missing[name] == nil {
			m.missing[name] = map[string]time.Time{}
		}
		m.missing[name][s] = since
		out = append(out, engine.OutsideContainer{Service: s, Removed: true, Since: since.UTC()})
	}
	return out
}

// outsideMark is the mark of the containers, nil for none. The whole stack is stopped when no container runs and each
// one left is marked, stopped through qhost or done with its work.
func outsideMark(marks []engine.OutsideContainer, cs []docker.Container, byQhost []string) *engine.OutsideStop {
	if len(marks) == 0 {
		return nil
	}
	o := &engine.OutsideStop{Whole: true, Containers: marks}
	ids := map[string]bool{}
	for _, c := range marks {
		ids[c.ID] = true
		if c.Since.After(o.Since) {
			o.Since = c.Since
		}
	}
	for _, c := range cs {
		if isUp(c) || !ids[c.ID] && !slices.Contains(byQhost, c.ID) && !completedOneShot(c) {
			o.Whole = false
		}
	}
	return o
}

func sameOutside(a, b *engine.OutsideStop) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Whole == b.Whole && a.Since.Equal(b.Since) && slices.EqualFunc(a.Containers, b.Containers, func(x, y engine.OutsideContainer) bool {
		return x.ID == y.ID && x.Service == y.Service && x.Name == y.Name && x.Removed == y.Removed && x.Since.Equal(y.Since)
	})
}

// onlyName is the name of the container, or the service of an unknown one, when there is just one.
func onlyName(cs []engine.OutsideContainer) string {
	switch {
	case len(cs) != 1:
		return ""
	case cs[0].Name == "":
		return cs[0].Service
	}
	return cs[0].Name
}

// remember keeps the names of the containers of the own stacks, and of those that are gone as long as an event tells
// of their end.
func (m *containerMonitor) remember(byStack map[string][]docker.Container) {
	next := map[string]knownContainer{}
	for _, cs := range byStack {
		for _, c := range cs {
			next[c.ID] = knownContainer{serviceOf(c), c.Name, completedOneShot(c)}
		}
	}
	for id, k := range m.known {
		if _, ok := next[id]; !ok && m.events.has(id) {
			next[id] = k
		}
	}
	m.known = next
}

// stoppedByQhost returns the marked containers of the stack that were stopped through qhost. A mark ends when the
// container runs again or is gone.
func (m *containerMonitor) stoppedByQhost(name string, st engine.StackState, all []docker.Container) map[string]bool {
	stopped := map[string]bool{}
	var drop []string
	for _, id := range st.StoppedContainers {
		if slices.ContainsFunc(all, func(c docker.Container) bool { return c.ID == id && c.State != "running" }) {
			stopped[id] = true
		} else {
			drop = append(drop, id)
		}
	}
	if len(drop) > 0 {
		if err := m.Engine.UpdateStoppedContainers(name, nil, drop); err != nil {
			m.Log.Warn("container monitor cannot store its record", "stack", name, "error", err)
			for _, id := range drop {
				stopped[id] = true
			}
		}
	}
	return stopped
}

// rest ends the failure and the repair of a stack that is not monitored without a word. The count of the repair stays,
// so a stop and start does not lift the limit.
func (m *containerMonitor) rest(name string, st engine.StackState) {
	delete(m.clean, name)
	if st.Failure != nil {
		m.record(name, nil, st.Services)
	}
	m.endAttempts(name, st.Repair)
}

// endAttempts takes the next attempt of a repair back.
func (m *containerMonitor) endAttempts(name string, r *engine.Repair) {
	if r != nil && r.Halted == nil && !r.Next.IsZero() {
		next := *r
		next.Next = time.Time{}
		m.recordRepair(name, &next)
	}
}

// planBeside is planRepair for a stack that may be stopped in part. Every attempt then restarts only the containers
// that failed, so none starts what was stopped. A stop outside qhost also rolls back no update: it may be the cause.
func (m *containerMonitor) planBeside(now time.Time, name string, st engine.StackState, out outsideView, f engine.Failure,
	kind, container string, failed []string) (repairAttempt, bool) {
	obs := observing(st, f)
	if out.any() {
		obs = nil
	}
	a, ok := m.planRepair(now, name, st.Repair, obs, f, kind, container, failed)
	if out.any() || len(st.StoppedContainers) > 0 {
		a.containers = failed
	}
	return a, ok
}
