package service

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// outsideInfo is the wire form of a stop outside qhost.
func outsideInfo(o *engine.OutsideStop) *control.OutsideStopInfo {
	if o == nil {
		return nil
	}
	out := &control.OutsideStopInfo{Since: o.Since, Whole: o.Whole, Containers: make([]control.OutsideContainerInfo, 0, len(o.Containers))}
	for _, c := range o.Containers {
		out.Containers = append(out.Containers, control.OutsideContainerInfo{Service: printable(c.Service), Name: printable(c.Name),
			Removed: c.Removed, Since: c.Since})
	}
	return out
}

// stopMarks returns the marks of a stack of the source stopped through qhost and of one with containers stopped outside
// it, nil for none.
func (s *source) stopMarks(name string) (*control.HoldInfo, *control.OutsideStopInfo) {
	st, ok, err := s.eng.Stack(name)
	switch {
	case err != nil || !ok:
		return nil, nil
	case st.Stopped != nil:
		return &control.HoldInfo{Since: st.Stopped.Since}, nil
	}
	return nil, outsideInfo(st.Outside)
}

// stoppedOutsideEvent is the notice of a stop outside qhost.
func stoppedOutsideEvent(ev MonitorEvent) notifier.Event {
	out := notifier.Event{Type: notifier.EventStoppedOutside, Stack: ev.Stack, Container: ev.Container, WholeStack: ev.Outside.Whole,
		Since: ev.Since, Time: ev.Time}
	for _, c := range ev.Stopped {
		if n := onlyName([]engine.OutsideContainer{c}); n != "" {
			out.Stopped = append(out.Stopped, n)
		}
	}
	return out
}
