package hostservice

import (
	"context"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/heavy"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
	"github.com/castrowithcee/qatlas-host/internal/security/assess"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

const (
	// reportHistory is how many periods the score history of a report covers, the current one included.
	reportHistory = 8
	// reportRecent is how many anomalies of the period a report lists.
	reportRecent = 10
)

// reportPeriod is a period of the report: the daily one every day, the weekly one on Mondays, both at the start of
// the place for the updates of the host.
type reportPeriod struct {
	name   string
	length time.Duration
	monday bool
}

var reportPeriods = []reportPeriod{
	{name: notifier.ReportDaily, length: 24 * time.Hour},
	{name: notifier.ReportWeekly, length: 7 * 24 * time.Hour, monday: true},
}

func (p reportPeriod) key() string { return "report." + p.name }

// reportDue sends a report for each period whose time has come since its last report. The meta key of a period holds
// its last time: a time missed while the service was off is made up once, at the next look, and the first look with
// no key only notes the time, so nothing from before is made up. The report waits for its turn among the heavy tasks,
// at most until the end of the slot, so it never runs while a backup does.
func (a *securityAssessor) reportDue(ctx context.Context) {
	if a.hooks.Schedule == nil {
		return
	}
	sched := a.schedule()
	now := a.now()
	var due []reportPeriod
	var times []time.Time
	for _, p := range reportPeriods {
		at, err := p.last(sched, now)
		a.warn("zone", "the time zone of the schedule is unknown, so no security report is sent", err)
		if err != nil {
			continue
		}
		last, ok, err := a.store.Meta(ctx, p.key())
		a.warn("store", "the security store cannot be read", err)
		switch {
		case err != nil:
		case !ok:
			a.warn("store", "the security store cannot be written", a.store.SetMeta(ctx, p.key(), at.Unix()))
		case at.Unix() > last:
			due, times = append(due, p), append(times, at)
		}
	}
	if len(due) == 0 {
		return
	}
	turn, ok := a.takeTurn(ctx, sched, now)
	if !ok {
		return
	}
	reports := a.reports(ctx, due)
	turn.Release()
	for i, r := range reports {
		// The time is stored before the report is sent: a restart between the two loses a report rather than
		// sending it twice.
		a.warn("store", "the security store cannot be written", a.store.SetMeta(ctx, due[i].key(), times[i].Unix()))
		if a.submit != nil {
			a.submit(notifier.Event{Type: notifier.EventSecurityReport, Time: r.To, Report: &r})
		}
	}
}

// schedule reads the schedule of the host; one that cannot be read gives the default schedule.
func (a *securityAssessor) schedule() schedule.Schedule {
	s, err := a.hooks.Schedule()
	a.warn("schedule", "the schedule cannot be read, so the security report keeps the time of the default schedule", err)
	if err != nil {
		return schedule.Default()
	}
	return s
}

// last returns the last time of the period at or before now, on the wall clock of the zone of the schedule.
func (p reportPeriod) last(s schedule.Schedule, now time.Time) (time.Time, error) {
	loc, err := window.Window{Zone: s.Zone}.Location()
	if err != nil {
		return time.Time{}, err
	}
	start := 0
	for _, pl := range s.Places() {
		if pl.Name == schedule.PlaceHostUpdates {
			start = pl.Start
		}
	}
	n := now.In(loc)
	for day := 0; ; day-- {
		t := time.Date(n.Year(), n.Month(), n.Day()+day, start/60, start%60, 0, 0, loc)
		if !t.After(n) && (!p.monday || t.Weekday() == time.Monday) {
			return t, nil
		}
	}
}

// takeTurn waits for the turn of the report in the line of heavy tasks until the end of the slot of the updates of
// the host. It returns false when ctx ended; without a line the report needs no turn.
func (a *securityAssessor) takeTurn(ctx context.Context, sched schedule.Schedule, now time.Time) (*heavy.Turn, bool) {
	if a.hooks.Line == nil {
		return nil, true
	}
	until, err := sched.SlotEnd(schedule.PlaceHostUpdates, now)
	if err != nil {
		until = now
	}
	turn, err := a.hooks.Line.Take(ctx, heavy.Report, until, nil)
	if err != nil {
		return nil, false
	}
	if note := turn.Note(); note != "" {
		a.log.Info("security report: " + note)
	}
	return turn, true
}

// reports makes a fresh assessment and the report of each period from it.
func (a *securityAssessor) reports(ctx context.Context, periods []reportPeriod) []notifier.SecurityReport {
	r := a.assess(ctx)
	now := a.now()
	base := notifier.SecurityReport{Score: r.Score,
		Open:        notifier.SecurityOpen{Critical: r.Open.Critical, Important: r.Open.Important, Note: r.Open.Note},
		WithoutRoot: !r.CheckedWithRoot && slices.ContainsFunc(r.Checks, func(c assess.Check) bool { return c.State == assess.StateNeedsRoot })}
	for _, c := range r.Checks {
		if c.State == assess.StateUnavailable {
			base.Notes = append(base.Notes, c.Note)
		}
	}
	for _, n := range r.Notes {
		if n != assess.RootHint {
			base.Notes = append(base.Notes, n)
		}
	}
	base.Bans, base.Notes = a.reportBans(ctx, base.Notes)
	base.Updates, base.Notes = a.reportUpdates(ctx, base.Notes)
	out := make([]notifier.SecurityReport, 0, len(periods))
	for _, p := range periods {
		out = append(out, a.periodReport(ctx, base, p, now))
	}
	return out
}

// periodReport fills base with what the store holds of the period ending at now.
func (a *securityAssessor) periodReport(ctx context.Context, base notifier.SecurityReport, p reportPeriod, now time.Time) notifier.SecurityReport {
	r := base
	r.Notes = slices.Clone(base.Notes)
	r.Period, r.From, r.To = p.name, now.Add(-p.length), now
	ends := make([]time.Time, 0, reportHistory)
	for i := reportHistory - 1; i >= 0; i-- {
		ends = append(ends, now.Add(-time.Duration(i)*p.length))
	}
	var err error
	if r.History, err = a.store.Scores(ctx, ends); err != nil {
		r.Notes = append(r.Notes, "the history of the score could not be read")
	}
	opened, gone, err := a.store.FindingChanges(ctx, r.From, r.To)
	if err != nil {
		r.Notes = append(r.Notes, "the new and fixed findings could not be read")
	}
	for _, f := range opened {
		r.New = append(r.New, notifier.SecurityFinding{ID: f.ID, Subject: f.Subject, Urgency: f.Urgency, Why: f.Why})
	}
	for _, f := range gone {
		r.Fixed = append(r.Fixed, notifier.SecurityFinding{ID: f.ID, Subject: f.Subject, Urgency: f.Urgency, Why: f.Why})
	}
	counts, recent, err := a.store.Between(ctx, r.From, r.To, reportRecent)
	if err != nil {
		r.Notes = append(r.Notes, "the unusual events could not be read")
	}
	for _, c := range counts {
		r.Anomalies = append(r.Anomalies, notifier.SecurityCount{Kind: c.Kind, Count: c.Count})
	}
	for _, x := range recent {
		r.Recent = append(r.Recent, notifier.SecurityAnomaly{Time: x.Time, Kind: x.Kind, User: x.User, Address: x.Address, Detail: x.Detail})
	}
	var note string
	if r.Bans, note = a.periodBans(ctx, r.Bans, r.From, r.To); note != "" {
		r.Notes = append(r.Notes, note)
	}
	r.Notes = distinctNotes(r.Notes)
	return r
}

// distinctNotes keeps each note once, at its first place: several checks give the same note when one reading fails.
func distinctNotes(notes []string) []string {
	seen := make(map[string]bool, len(notes))
	out := notes[:0]
	for _, n := range notes {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

// reportBans adds the addresses blocked now of each tool; what cannot be read becomes a note.
func (a *securityAssessor) reportBans(ctx context.Context, notes []string) ([]notifier.SecurityBans, []string) {
	if a.hooks.Bans == nil {
		return nil, notes
	}
	var bans []notifier.SecurityBans
	res, err := a.hooks.Bans(ctx)
	if err != nil {
		notes = append(notes, "the bans of fail2ban could not be read through the root helper")
	}
	for _, t := range res.Tools {
		b := notifier.SecurityBans{Tool: t.Tool}
		switch t.State {
		case control.BanStateOK:
		case control.BanStateNotInstalled:
			b.State = notifier.BanNotInstalled
		case control.BanStateNotRunning:
			b.State = notifier.BanNotRunning
		default:
			notes = append(notes, "the bans of "+t.Tool+" could not be read: "+t.State)
			continue
		}
		for _, x := range res.Bans {
			if x.Tool == t.Tool && !slices.Contains(b.Addresses, x.Address) {
				b.Addresses = append(b.Addresses, x.Address)
			}
		}
		b.Count = len(b.Addresses)
		bans = append(bans, b)
	}
	if res.Truncated {
		notes = append(notes, "the list of blocked addresses is not complete")
	}
	return bans, notes
}

// reportUpdates reads the pending updates; what cannot be read becomes a note.
func (a *securityAssessor) reportUpdates(ctx context.Context, notes []string) (*notifier.SecurityUpdates, []string) {
	if a.hooks.Updates == nil {
		return nil, notes
	}
	ov, err := a.hooks.Updates(ctx)
	switch {
	case err != nil:
		return nil, append(notes, "the pending updates could not be read")
	case !ov.Supported:
		return nil, append(notes, "qhost does not know the package manager of this host, so the pending updates are not listed")
	}
	u := &notifier.SecurityUpdates{Pending: len(ov.Updates), RebootRequired: ov.Reboot.Required}
	for _, x := range ov.Updates {
		if x.Security {
			u.Security++
		}
	}
	return u, notes
}

// readUpdates reads the pending updates of the host as the assessment does.
func readUpdates(ctx context.Context) (pkgmgr.Overview, error) {
	return pkgmgr.Read(ctx, pkgmgr.SystemEnv())
}
