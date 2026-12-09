package hostservice

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/heavy"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
	"github.com/castrowithcee/qatlas-host/internal/security/assess"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

// assessRig replaces everything the assessment and the report read. Its clock is moved by the test only while no
// goroutine of the assessor runs.
type assessRig struct {
	now      time.Time
	findings []assess.Finding
	checks   []assess.Check
	accepted []assess.Finding
	notes    []string
	schedErr error
	bans     control.SoftwareBansResult
	bansErr  error
	updates  pkgmgr.Overview
	updErr   error
	line     *heavy.Line
	// onAssess runs in each assessment; a test of the line of heavy tasks sets it.
	onAssess func()

	mu   sync.Mutex
	sent []notifier.Event
}

// rigSchedule has its place for the updates of the host at 05:00 UTC every day.
var rigSchedule = schedule.FromWindow(window.Window{Days: window.EveryDay, Start: 3 * 60, Duration: 2 * time.Hour, Zone: "UTC"}, 2*time.Hour)

// monday is a Monday at the time of the report.
var monday = time.Date(2026, 3, 2, 5, 0, 0, 0, time.UTC)

func newAssessRig() *assessRig {
	return &assessRig{now: monday.Add(2*24*time.Hour + 7*time.Hour), checks: []assess.Check{{ID: "c", State: assess.StateFindings}}}
}

func (r *assessRig) hooks() securityHooks {
	return securityHooks{
		Assess: func(context.Context) assess.Report {
			if r.onAssess != nil {
				r.onAssess()
			}
			rep := assess.Report{Findings: slices.Clone(r.findings), Accepted: r.accepted, Checks: r.checks, Notes: r.notes, Score: 100}
			for _, f := range r.findings {
				switch f.Urgency {
				case assess.Critical:
					rep.Score, rep.Open.Critical = rep.Score-25, rep.Open.Critical+1
				case assess.Important:
					rep.Score, rep.Open.Important = rep.Score-8, rep.Open.Important+1
				default:
					rep.Score, rep.Open.Note = rep.Score-2, rep.Open.Note+1
				}
			}
			return rep
		},
		Schedule: func() (schedule.Schedule, error) { return rigSchedule, r.schedErr },
		Bans:     func(context.Context) (control.SoftwareBansResult, error) { return r.bans, r.bansErr },
		Updates:  func(context.Context) (pkgmgr.Overview, error) { return r.updates, r.updErr },
		Line:     r.line,
	}
}

func (r *assessRig) assessor(t *testing.T) *securityAssessor {
	t.Helper()
	store, err := securitystore.Open(filepath.Join(t.TempDir(), securitystore.File))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return &securityAssessor{store: store, hooks: r.hooks(), now: func() time.Time { return r.now }, warned: map[string]bool{},
		log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		submit: func(ev notifier.Event) bool {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.sent = append(r.sent, ev)
			return true
		}}
}

// take returns the events sent since the last take.
func (r *assessRig) take() []notifier.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.sent
	r.sent = nil
	return out
}

func finding(id string, u assess.Urgency) assess.Finding {
	return assess.Finding{ID: id, Check: "c", Urgency: u, Subject: "subject of " + id, Why: "why " + id}
}

func (r *assessRig) expectTypes(t *testing.T, want ...string) []notifier.Event {
	t.Helper()
	got := r.take()
	var types []string
	for _, e := range got {
		types = append(types, e.Type)
	}
	if !slices.Equal(types, want) {
		t.Fatalf("sent %v, want %v", types, want)
	}
	return got
}

func TestSecurityAssessmentRaisesNothingForTheFindingsOfItsFirstRun(t *testing.T) {
	r, ctx := newAssessRig(), context.Background()
	a := r.assessor(t)
	r.findings = []assess.Finding{finding("ssh.password", assess.Critical)}
	a.assess(ctx)
	a.assess(ctx)
	r.expectTypes(t)
}

func TestSecurityAssessmentAlertsOnANewCriticalFindingOnceAndCollectsOthers(t *testing.T) {
	r, ctx := newAssessRig(), context.Background()
	a := r.assessor(t)
	a.assess(ctx)
	r.now = r.now.Add(assessInterval)
	r.findings = []assess.Finding{finding("ssh.password", assess.Critical), finding("updates.auto", assess.Important), finding("admins.many", assess.Note)}
	a.assess(ctx)
	got := r.expectTypes(t, notifier.EventSecurityAlert, notifier.EventSecurityFinding, notifier.EventSecurityFinding)
	if is := got[0].Issue; is == nil || is.ID != "ssh.password" || is.Urgency != "critical" || is.Subject != "subject of ssh.password" ||
		is.Why != "why ssh.password" || !got[0].Time.Equal(r.now) {
		t.Fatalf("alert %+v at %v", got[0].Issue, got[0].Time)
	}
	r.now = r.now.Add(assessInterval)
	a.assess(ctx)
	r.expectTypes(t)
}

func TestSecurityAssessmentAlertsAgainOnAFindingThatCameBack(t *testing.T) {
	r, ctx := newAssessRig(), context.Background()
	a := r.assessor(t)
	a.assess(ctx)
	critical := []assess.Finding{finding("ssh.password", assess.Critical)}
	for _, step := range []struct {
		findings []assess.Finding
		want     []string
	}{{critical, []string{notifier.EventSecurityAlert}}, {nil, nil}, {critical, []string{notifier.EventSecurityAlert}}} {
		r.now, r.findings = r.now.Add(assessInterval), step.findings
		a.assess(ctx)
		r.expectTypes(t, step.want...)
	}
}

func TestSecurityAssessmentIgnoresAcceptedFindingsAndChecksThatCouldNotSay(t *testing.T) {
	r, ctx := newAssessRig(), context.Background()
	a := r.assessor(t)
	a.assess(ctx)
	r.accepted = []assess.Finding{finding("ssh.password", assess.Critical)}
	a.assess(ctx)
	r.expectTypes(t)
	// A finding whose check cannot run this time is not gone, so it is no news when the check runs again.
	r.accepted, r.findings = nil, []assess.Finding{finding("updates.security", assess.Important)}
	a.assess(ctx)
	r.findings, r.checks = nil, []assess.Check{{ID: "c", State: assess.StateUnavailable}}
	a.assess(ctx)
	r.findings, r.checks = []assess.Finding{finding("updates.security", assess.Important)}, []assess.Check{{ID: "c", State: assess.StateFindings}}
	a.assess(ctx)
	r.expectTypes(t, notifier.EventSecurityFinding)
}
