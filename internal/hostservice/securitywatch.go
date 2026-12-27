package hostservice

import (
	"context"
	"log/slog"
	"net/netip"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/heavy"
	"github.com/castrowithcee/qatlas-host/internal/host/filecheck"
	"github.com/castrowithcee/qatlas-host/internal/host/loginsession"
	"github.com/castrowithcee/qatlas-host/internal/host/persistence"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/programcheck"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
	"github.com/castrowithcee/qatlas-host/internal/security/assess"
)

const (
	// securityInterval is the time between two looks. A look costs one short run of the root helper for the logins
	// since the last one, one for the keys, and a read of passwd, group and /proc/net, so a minute is cheap and
	// still quick for what only needs to be seen the same hour.
	securityInterval = time.Minute
	// failThreshold failed logins from one address within failWindow are reported once. An admin mistyping a
	// password a few times stays below it, a script guessing passwords does not.
	failThreshold = 10
	failWindow    = 10 * time.Minute
	// ephemeralUDPPort is where the ports of UDP clients begin (the default range of Linux). A client socket that
	// is bound and not connected looks like a listener, so those ports are not news.
	ephemeralUDPPort = 32768
	// authRounds bounds the reads of one look when the helper answers a full page each time.
	authRounds = 100
	// authMargin keeps the cursor inside what the helper reads when the service was off for a long time.
	authMargin = time.Minute
)

// The sources of the watch, each with a baseline of its own: a source that cannot be read at the first look,
// such as the helper before it is set up, gets its baseline when it can, and raises no alarm for it.
const (
	srcAuth   = "auth"
	srcKeys   = "keys"
	srcAdmins = "admins"
	srcPorts  = "ports"
	// srcBreakIn is the judgement of break-ins: a host that had its logins baseline before gets this one as well.
	srcBreakIn = "breakin"
	// srcPersistence are the programs that run again by themselves or with the rights of root.
	srcPersistence = "persistence"
	// srcPrograms are the programs that differ from their packages.
	srcPrograms = "programs"
)

// securityHooks replace the outside world of the watch. A zero field means the real one; tests set them.
type securityHooks struct {
	Auth   func(ctx context.Context, since time.Time) (roothelper.AuthEvents, error)
	Keys   func(ctx context.Context) (roothelper.SSHKeys, error)
	Admins func() ([]string, error)
	// Persistence reads the programs that run again by themselves or with the rights of root.
	Persistence func(ctx context.Context) (persistence.Report, error)
	// Programs reads the last daily comparison of the installed programs with their packages, false when there is none.
	Programs func(now time.Time) (programcheck.Report, bool, error)
	// Files reads the last daily look for changed system files, false when there is none. FilesOn tells whether the software
	// recipe for it is installed.
	Files   func(now time.Time) (filecheck.Report, bool, error)
	FilesOn func() bool
	// Ports lists the protocol and port of every socket that waits for connections, with its address.
	Ports func() []securityPort
	// Assess makes the security assessment; nil turns the assessment and the report off. Schedule reads the
	// schedule of the host; nil turns the report off.
	Assess   func(ctx context.Context) assess.Report
	Schedule func() (schedule.Schedule, error)
	// Bans reads the blocked addresses and Updates the pending updates for the report; nil leaves them out.
	Bans    func(ctx context.Context) (control.SoftwareBansResult, error)
	Updates func(ctx context.Context) (pkgmgr.Overview, error)
	// Sessions lists the login sessions and WaysIn the administrators who can still log in, for the countermeasures of a
	// suspicion.
	Sessions func(ctx context.Context) ([]loginsession.Session, error)
	WaysIn   func(ctx context.Context) (roothelper.Admins, error)
	// Line is the line of heavy tasks the report takes its turn in; nil takes none.
	Line *heavy.Line
}

type securityPort struct {
	Proto, Address string
	Port           int
}

// securityWatch looks for what is new on the host: logins from unknown origins, many failed logins, logins as
// root, new administrators, new SSH keys and new open ports. Each is stored and reported as an event. One
// goroutine drives it; Mark may run beside it.
type securityWatch struct {
	store  *securitystore.Store
	hooks  securityHooks
	now    func() time.Time
	submit func(notifier.Event) bool
	log    *slog.Logger
	warned map[string]bool
	// fails holds the times of the failed logins of each address within failWindow, alerted when the address was
	// last reported. Both live in memory only: a restart forgets a burst in progress, which is reported when it goes on.
	fails   map[string][]time.Time
	alerted map[string]time.Time
	// persistenceAt is the last look at the traces, busySince since when looks were skipped for changes on the host.
	persistenceAt, busySince time.Time
	// banTools holds the state of each blocking tool as the last look read it.
	banTools map[string]string
	// proposals keeps the countermeasures that the watch proposes; nil proposes none. recordOwn writes the action log.
	proposals *proposals.Store
	recordOwn func(action string, start time.Time)
	// settled says that no suspicion is open and none left an open proposal behind.
	settled bool
	// gaps are the countermeasures not proposed, by suspicion, as the last look left them.
	gapMu sync.Mutex
	gaps  map[int64][]control.HostCountermeasureGap
}

func (w *securityWatch) run(ctx context.Context) {
	t := time.NewTicker(securityInterval)
	defer t.Stop()
	for {
		w.look(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		_ = w.store.Prune(ctx, w.now())
	}
}

func (w *securityWatch) look(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	// Before the logins, so a ban is known when a login after it is judged.
	w.lookBans(ctx)
	w.lookAuth(ctx)
	w.lookKeys(ctx)
	w.lookAdmins(ctx)
	w.lookPorts(ctx)
	// After the logins, so a suspicion of this look makes its findings urgent.
	w.lookPersistence(ctx)
	w.lookPrograms(ctx)
	w.lookFiles(ctx)
	// After the keys, so a key of this look is proposed for removal at once.
	w.answer(ctx)
}

// warn logs a condition once until it is over.
func (w *securityWatch) warn(key, msg string, err error) {
	if w.warned == nil {
		w.warned = map[string]bool{}
	}
	warnOnce(w.log, w.warned, key, msg, err)
}

// warnOnce logs a condition once until it is over; warned holds the conditions logged.
func warnOnce(log *slog.Logger, warned map[string]bool, key, msg string, err error) {
	if err == nil {
		delete(warned, key)
		return
	}
	if !warned[key] {
		warned[key] = true
		log.Warn(msg, "error", err)
	}
}

// baselined tells whether the source has its baseline; a store that cannot be read counts as having it, so a
// broken store raises no alarm.
func (w *securityWatch) baselined(ctx context.Context, src string) bool {
	_, ok, err := w.store.Meta(ctx, "baseline."+src)
	w.warn("store", "the security store cannot be read", err)
	return ok || err != nil
}

func (w *securityWatch) setBaselined(ctx context.Context, src string) {
	w.warn("store", "the security store cannot be written", w.store.SetMeta(ctx, "baseline."+src, 1))
}

// report stores an anomaly and then sends its event: a restart between the two steps loses a report rather than
// sending it twice. A suspicion is stored already, in its own table.
func (w *securityWatch) report(ctx context.Context, a securitystore.Anomaly) {
	if a.Kind != securitystore.KindBreakInSuspicion {
		var err error
		a, err = w.store.Add(ctx, a)
		w.warn("store", "the security store cannot be written", err)
	}
	if w.submit == nil {
		return
	}
	ev := notifier.Event{Type: a.Kind, User: a.User, Address: a.Address, Detail: a.Detail, Count: a.Count, Time: a.Time,
		Subject: notifier.Subject{Area: "security", Name: a.Kind + " " + a.Address + a.User + a.Detail}}
	if a.Kind == securitystore.KindBreakInSuspicion {
		// The message says that the proposals are ready, so they are made before it goes out.
		w.answer(ctx)
		ev.Proposals, ev.NoBlockingTool = w.readyAnswers(a.ID)
	}
	w.submit(ev)
}

// lookAuth reads the logins since the cursor, a second and the number of events of that second already handled,
// because the helper reads from a second on. The baseline reads the whole lookback of the helper and learns its
// origins without a report.
func (w *securityWatch) lookAuth(ctx context.Context) {
	if w.hooks.Auth == nil {
		return
	}
	quiet := !w.baselined(ctx, srcAuth)
	// The first look that judges break-ins learns the failed logins of the day before and raises no suspicion.
	learn := !w.baselined(ctx, srcBreakIn)
	if learn && !quiet && !w.learnFailures(ctx) {
		return
	}
	defer func() { w.warn("store", "the security store cannot be written", w.store.TrimFailures(ctx)) }()
	cur := w.authCursor(ctx, quiet)
	for range authRounds {
		next, truncated, err := w.authRound(ctx, cur, quiet, learn)
		w.warn("auth", "the logins cannot be read through the root helper", err)
		if err != nil {
			return
		}
		moved := next != cur
		cur = next
		if !truncated || !moved {
			break
		}
	}
	if quiet {
		// Without events the cursor starts at the present, so the next look does not read the whole lookback again.
		if _, ok, _ := w.store.Meta(ctx, "auth.sec"); !ok {
			_ = w.store.SetMeta(ctx, "auth.sec", w.now().Unix())
		}
		w.setBaselined(ctx, srcAuth)
	}
	if learn {
		w.setBaselined(ctx, srcBreakIn)
	}
}

// authCursor is where the read of the logins goes on: the second of the last event handled and how many events
// of that second were handled. The baseline, and a service that was off longer than the helper reads back, start at
// the oldest second the helper allows; a store without a cursor starts at the present.
type authCursor struct{ sec, done int64 }

func (w *securityWatch) authCursor(ctx context.Context, quiet bool) authCursor {
	now := w.now()
	floor := now.Add(-roothelper.MaxLookback + authMargin).Unix()
	sec, _, _ := w.store.Meta(ctx, "auth.sec")
	done, _, _ := w.store.Meta(ctx, "auth.done")
	switch {
	case quiet || (sec != 0 && sec < floor):
		return authCursor{floor, 0}
	case sec == 0:
		return authCursor{now.Unix(), 0}
	}
	return authCursor{sec, done}
}

// authRound reads the logins from the cursor once, handles the new ones, stores the cursor and then reports what
// it found. It returns the new cursor and whether the helper has more.
func (w *securityWatch) authRound(ctx context.Context, cur authCursor, quiet, learn bool) (authCursor, bool, error) {
	res, err := w.hooks.Auth(ctx, time.Unix(cur.sec, 0))
	if err != nil {
		return cur, false, err
	}
	var found []securitystore.Anomaly
	next := eachNew(res.Events, cur, func(e roothelper.AuthEvent, seq int64) {
		found = append(found, w.handleLogin(ctx, e, seq, quiet, learn)...)
	})
	if next != cur {
		w.warn("store", "the security store cannot be written", cmpErr(w.store.SetMeta(ctx, "auth.sec", next.sec), w.store.SetMeta(ctx, "auth.done", next.done)))
	}
	for _, a := range found {
		w.report(ctx, a)
	}
	return next, res.Truncated, nil
}

// eachNew calls handle for each event after the cursor, with its position within its second, and returns the cursor
// behind the last one.
func eachNew(events []roothelper.AuthEvent, cur authCursor, handle func(e roothelper.AuthEvent, seq int64)) authCursor {
	next, skip := cur, cur.done
	for _, e := range events {
		at := e.Time.Unix()
		switch {
		case at < next.sec:
			continue
		case at == next.sec && skip > 0:
			skip--
			continue
		case at > next.sec:
			next, skip = authCursor{at, 0}, 0
		}
		next.done++
		handle(e, next.done)
	}
	return next
}

func cmpErr(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

// handleLogin learns from one login and returns what it reports. With quiet it only learns, with learn it raises no
// suspicion of a break-in.
func (w *securityWatch) handleLogin(ctx context.Context, e roothelper.AuthEvent, seq int64, quiet, learn bool) []securitystore.Anomaly {
	key, isAddress := originKey(e.From)
	if isAddress {
		e.From = key
	}
	if !e.Success {
		if isAddress {
			w.warn("store", "the security store cannot be written", w.store.AddFailure(ctx, e.From, e.Time, seq))
		}
		if !quiet {
			if a, ok := w.failed(e); ok {
				return []securitystore.Anomaly{a}
			}
		}
		return nil
	}
	var out []securitystore.Anomaly
	seen, known, err := w.store.Origin(ctx, e.From)
	w.warn("store", "the security store cannot be read", err)
	w.warn("store", "the security store cannot be written", w.store.SeeOrigin(ctx, e.From, e.Time, quiet))
	if quiet {
		return nil
	}
	if e.Root {
		out = append(out, securitystore.Anomaly{Time: e.Time, Kind: securitystore.KindLoginRoot, User: e.User, Address: e.From})
	}
	var suspect bool
	if isAddress && !known && !learn {
		var a *securitystore.Anomaly
		if a, suspect = w.suspect(ctx, e); a != nil {
			out = append(out, *a)
		}
	}
	if !seen && err == nil {
		origin := securitystore.Anomaly{Time: e.Time, Kind: securitystore.KindLoginNewOrigin, User: e.User, Address: e.From}
		if suspect {
			// The suspicion reports this login; the new origin only goes to the history.
			_, addErr := w.store.Add(ctx, origin)
			w.warn("store", "the security store cannot be written", addErr)
		} else {
			out = append(out, origin)
		}
	}
	return out
}

// failed counts a failed login and says when its address crossed the threshold, once for each burst.
func (w *securityWatch) failed(e roothelper.AuthEvent) (securitystore.Anomaly, bool) {
	if w.fails == nil {
		w.fails, w.alerted = map[string][]time.Time{}, map[string]time.Time{}
	}
	cut := e.Time.Add(-failWindow)
	list := slices.DeleteFunc(append(w.fails[e.From], e.Time), func(t time.Time) bool { return t.Before(cut) })
	w.fails[e.From] = list
	if len(list) < failThreshold {
		return securitystore.Anomaly{}, false
	}
	if last, ok := w.alerted[e.From]; ok && !last.Before(cut) {
		return securitystore.Anomaly{}, false
	}
	w.alerted[e.From] = e.Time
	return securitystore.Anomaly{Time: e.Time, Kind: securitystore.KindLoginFailures, User: e.User, Address: e.From, Count: len(list)}, true
}

// lookKeys reports the SSH keys that are new since the last look. A key that left and came back is new again. The
// keys of an account the helper could not read stay as they are, and an incomplete list changes nothing.
func (w *securityWatch) lookKeys(ctx context.Context) {
	if w.hooks.Keys == nil {
		return
	}
	res, err := w.hooks.Keys(ctx)
	w.warn("keys", "the SSH keys cannot be read through the root helper", err)
	if err != nil || res.Truncated {
		return
	}
	cur := make([]string, 0, len(res.Keys))
	for _, k := range res.Keys {
		cur = append(cur, k.User+"\t"+k.Fingerprint)
	}
	protect := func(item string) bool { return slices.Contains(res.Unreadable, userOf(item)) }
	for _, item := range w.diff(ctx, srcKeys, cur, protect, true) {
		u, fp, _ := cutTab(item)
		w.report(ctx, securitystore.Anomaly{Time: w.now(), Kind: securitystore.KindSSHKeyAdded, User: u, Detail: fp})
	}
}

func userOf(item string) string { u, _, _ := cutTab(item); return u }

func cutTab(s string) (string, string, bool) {
	for i := range len(s) {
		if s[i] == '\t' {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

// lookAdmins reports the accounts that are in the administrator group now and were not before.
func (w *securityWatch) lookAdmins(ctx context.Context) {
	if w.hooks.Admins == nil {
		return
	}
	cur, err := w.hooks.Admins()
	w.warn("admins", "the administrators cannot be read", err)
	if err != nil {
		return
	}
	for _, name := range w.diff(ctx, srcAdmins, cur, nil, true) {
		w.report(ctx, securitystore.Anomaly{Time: w.now(), Kind: securitystore.KindAdminAdded, User: name})
	}
}

// lookPorts reports the ports that something listens on for the first time. A port that closed and opens again is
// not new, since programs that restart are common; sockets on loopback cannot be reached from outside and do not count.
func (w *securityWatch) lookPorts(ctx context.Context) {
	if w.hooks.Ports == nil {
		return
	}
	var cur []string
	for _, p := range w.hooks.Ports() {
		if addr, err := netip.ParseAddr(p.Address); err != nil || addr.IsLoopback() || (p.Proto == "udp" && p.Port >= ephemeralUDPPort) {
			continue
		}
		cur = append(cur, p.Proto+"/"+strconv.Itoa(p.Port))
	}
	for _, item := range w.diff(ctx, srcPorts, slices.Compact(slices.Sorted(slices.Values(cur))), nil, false) {
		w.report(ctx, securitystore.Anomaly{Time: w.now(), Kind: securitystore.KindPortOpened, Detail: item})
	}
}

// diff compares the items seen now with the stored ones and stores the change: it returns the new items, or none
// while the source has no baseline, which it then makes. With drop the items that left are forgotten, except those
// protect names.
func (w *securityWatch) diff(ctx context.Context, src string, cur []string, protect func(string) bool, drop bool) []string {
	kind := "state." + src
	first := !w.baselined(ctx, src)
	old, err := w.store.Items(ctx, kind)
	if err != nil {
		w.warn("store", "the security store cannot be read", err)
		return nil
	}
	var added, dropped []string
	have := map[string]bool{}
	for _, item := range cur {
		have[item] = true
		if !old[item] {
			added = append(added, item)
		}
	}
	if drop {
		for item := range old {
			if !have[item] && (protect == nil || !protect(item)) {
				dropped = append(dropped, item)
			}
		}
	}
	if err := w.store.SetItems(ctx, kind, added, dropped); err != nil {
		w.warn("store", "the security store cannot be written", err)
		return nil
	}
	if first {
		w.setBaselined(ctx, src)
		return nil
	}
	return added
}
