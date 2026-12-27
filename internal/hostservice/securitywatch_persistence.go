package hostservice

import (
	"context"
	"strconv"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/persistence"
	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const (
	// persistenceInterval is longer than securityInterval, since one look at the traces can take over a second.
	persistenceInterval = 5 * time.Minute
	// persistenceBusyWarn is how long looks can be skipped for changes on the host before the log says so.
	persistenceBusyWarn = 3 * time.Hour
)

// lookPersistence reports the new ways a program runs again by itself or with the rights of root that nothing explains.
// Every trace is stored, also an explained one, so that one is not news when the explanation is gone later. A look while
// the host is being changed says nothing.
func (w *securityWatch) lookPersistence(ctx context.Context) {
	now := w.now()
	if w.hooks.Persistence == nil || now.Sub(w.persistenceAt) < persistenceInterval-securityInterval/2 {
		return
	}
	w.persistenceAt = now
	rep, err := w.hooks.Persistence(ctx)
	w.warn("persistence", "the programs that run by themselves cannot be read through the root helper", err)
	if err != nil {
		return
	}
	if rep.Busy {
		if w.busySince.IsZero() {
			w.busySince = now
		} else if now.Sub(w.busySince) >= persistenceBusyWarn && !w.warned["persistence-busy"] {
			w.warned["persistence-busy"] = true
			w.log.Warn("the programs that run by themselves have not been checked for hours, since the host is being changed", "since", w.busySince)
		}
		return
	}
	w.busySince = time.Time{}
	delete(w.warned, "persistence-busy")
	seen := make([]securitystore.Trace, 0, len(rep.Traces))
	for _, t := range rep.Traces {
		seen = append(seen, securitystore.Trace{Key: t.Key(), Kind: t.Kind, Path: t.Path, User: t.User, Target: t.Target,
			Unexplained: persistence.Explain(t) == persistence.Unexplained})
	}
	quiet := !w.baselined(ctx, srcPersistence)
	added, err := w.store.SyncTraces(ctx, now, seen, rep.Missed, quiet)
	w.warn("store", "the security store cannot be written", err)
	if err != nil {
		return
	}
	if quiet {
		w.setBaselined(ctx, srcPersistence)
		return
	}
	w.reportTraces(ctx, added)
}

// reportTraces sends the events of the new findings, which are stored already. Programs that start by themselves are
// collected, unless a break-in is suspected.
func (w *securityWatch) reportTraces(ctx context.Context, found []securitystore.TraceFinding) {
	if len(found) == 0 || w.submit == nil {
		return
	}
	open, err := w.store.OpenSuspicions(ctx)
	w.warn("store", "the security store cannot be read", err)
	for _, f := range found {
		ev := notifier.Event{Type: traceEvent(f.Kind), User: f.User, Detail: traceDetail(f.Path, f.Target), Cause: f.Kind, Time: f.Time}
		ev.Urgent = ev.Type == notifier.EventAutostartAdded && len(open) > 0
		ev.Subject = notifier.Subject{Area: "security", Name: ev.Type + " " + f.Path + " " + strconv.FormatInt(f.ID, 10)}
		w.submit(ev)
	}
}

// traceEvent is the event of a finding of the kind.
func traceEvent(kind string) string {
	if kind == persistence.KindRootAccount || kind == persistence.KindPreload {
		return notifier.EventRootAccessAdded
	}
	return notifier.EventAutostartAdded
}

// traceDetail names the file and where it leads.
func traceDetail(path, target string) string {
	if target == "" {
		return path
	}
	return path + " -> " + target
}
