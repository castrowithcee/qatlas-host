package hostservice

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/heavy"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/security/assess"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

func periods(evs []notifier.Event) (out []string) {
	for _, e := range evs {
		if e.Type == notifier.EventSecurityReport && e.Report != nil {
			out = append(out, e.Report.Period)
		}
	}
	return out
}

func (r *assessRig) expectReports(t *testing.T, a *securityAssessor, want ...string) []notifier.Event {
	t.Helper()
	a.reportDue(context.Background())
	got := r.take()
	if p := periods(got); !slices.Equal(p, want) {
		t.Fatalf("at %v reports %v, want %v", r.now, p, want)
	}
	return got
}

func TestSecurityReportComesDailyAtTheTimeOfTheHostUpdatesAndMakesNothingUpAtItsFirstStart(t *testing.T) {
	r := newAssessRig()
	a := r.assessor(t)
	r.expectReports(t, a)
	thursday := monday.Add(3 * 24 * time.Hour)
	r.now = thursday.Add(-time.Minute)
	r.expectReports(t, a)
	r.now = thursday
	got := r.expectReports(t, a, notifier.ReportDaily)
	if rep := got[0].Report; !rep.From.Equal(thursday.Add(-24*time.Hour)) || !rep.To.Equal(thursday) {
		t.Fatalf("period %v to %v", rep.From, rep.To)
	}
	r.now = thursday.Add(time.Minute)
	r.expectReports(t, a)
}

func TestSecurityReportComesWeeklyOnMondaysOnly(t *testing.T) {
	r := newAssessRig()
	a := r.assessor(t)
	r.expectReports(t, a)
	for day := 3; day <= 9; day++ {
		r.now = monday.Add(time.Duration(day) * 24 * time.Hour)
		if r.now.Weekday() == time.Monday {
			got := r.expectReports(t, a, notifier.ReportDaily, notifier.ReportWeekly)
			if rep := got[1].Report; !rep.From.Equal(r.now.Add(-7 * 24 * time.Hour)) {
				t.Fatalf("weekly from %v", rep.From)
			}
			continue
		}
		r.expectReports(t, a, notifier.ReportDaily)
	}
}

func TestSecurityReportMadeUpOnceAfterTheServiceWasOff(t *testing.T) {
	r := newAssessRig()
	a := r.assessor(t)
	r.expectReports(t, a)
	// Off from Wednesday to the Tuesday after: several daily times and one weekly time were missed.
	r.now = monday.Add(8*24*time.Hour + 7*time.Hour)
	r.expectReports(t, a, notifier.ReportDaily, notifier.ReportWeekly)
	r.expectReports(t, a)
	r.now = r.now.Add(time.Hour)
	r.expectReports(t, a)
}

// dailyReport is the daily report of Tuesday after a Sunday with an important finding and a Monday on which it was
// fixed and a critical one came, with anomalies on both sides of the start of the period, bans and updates.
func dailyReport(t *testing.T) notifier.SecurityReport {
	t.Helper()
	r, ctx := newAssessRig(), context.Background()
	a := r.assessor(t)
	tuesday := monday.Add(24 * time.Hour)
	r.now, r.findings = monday.Add(-24*time.Hour), []assess.Finding{finding("updates.auto", assess.Important)}
	a.assess(ctx)
	r.now, r.findings = monday.Add(15*time.Hour), []assess.Finding{finding("ssh.password", assess.Critical)}
	a.assess(ctx)
	for _, x := range []securitystore.Anomaly{
		{Time: monday.Add(-time.Hour), Kind: securitystore.KindLoginRoot, User: "root", Address: "192.0.2.9"},
		{Time: monday.Add(20 * time.Hour), Kind: securitystore.KindLoginFailures, User: "demo", Address: "192.0.2.7", Count: 12},
		{Time: monday.Add(21 * time.Hour), Kind: securitystore.KindPortOpened, Detail: "tcp/8080"},
	} {
		if _, err := a.store.Add(ctx, x); err != nil {
			t.Fatal(err)
		}
	}
	// A ban from before the period is not counted in it.
	ban := func(jail, address string) securitystore.Ban {
		return securitystore.Ban{Tool: "fail2ban", Jail: jail, Address: address}
	}
	if err := a.store.SeeBans(ctx, monday.Add(-time.Hour), []securitystore.Ban{ban("sshd", "203.0.113.9")}, nil); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SeeBans(ctx, monday.Add(20*time.Hour), []securitystore.Ban{ban("sshd", "198.51.100.4"), ban("recidive", "198.51.100.4"), ban("sshd", "2001:db8::5")}, nil); err != nil {
		t.Fatal(err)
	}
	r.checks = append(r.checks, assess.Check{ID: "ssh", State: assess.StateNeedsRoot}, assess.Check{ID: "updates", State: assess.StateUnavailable, Note: "the updates could not be read"})
	r.notes = []string{assess.RootHint}
	r.bans = control.SoftwareBansResult{Tools: []control.SoftwareBanTool{{Tool: "fail2ban", State: control.BanStateOK}, {Tool: "crowdsec", State: control.BanStateNotInstalled}},
		Bans: []control.SoftwareBan{{Tool: "fail2ban", Jail: "sshd", Address: "198.51.100.4"}, {Tool: "fail2ban", Jail: "recidive", Address: "198.51.100.4"}, {Tool: "fail2ban", Jail: "sshd", Address: "2001:db8::5"}}}
	r.updates = pkgmgr.Overview{Supported: true, Updates: []pkgmgr.Update{{Package: "a", Security: true}, {Package: "b", Security: true}, {Package: "c"}}, Reboot: pkgmgr.Reboot{Required: true}}
	r.now = tuesday
	return a.reports(ctx, reportPeriods[:1])[0]
}

func TestSecurityReportHoldsTheScoreAndItsHistory(t *testing.T) {
	rep := dailyReport(t)
	if rep.Period != notifier.ReportDaily || rep.Score != 75 || rep.Open != (notifier.SecurityOpen{Critical: 1}) || !rep.WithoutRoot {
		t.Fatalf("head %+v", rep)
	}
	// Nothing before Sunday 05:00; 92 at the end of Sunday's and Monday's period, Monday's later 75 in Tuesday's, now.
	if !slices.Equal(rep.History, []int{92, 92, 75}) {
		t.Fatalf("history %v", rep.History)
	}
}

func TestSecurityReportHoldsTheFindingsAndAnomaliesOfThePeriod(t *testing.T) {
	rep := dailyReport(t)
	if len(rep.New) != 1 || rep.New[0].ID != "ssh.password" || rep.New[0].Urgency != "critical" || len(rep.Fixed) != 1 || rep.Fixed[0].ID != "updates.auto" {
		t.Fatalf("new %+v fixed %+v", rep.New, rep.Fixed)
	}
	if !slices.Equal(rep.Anomalies, []notifier.SecurityCount{{Kind: notifier.EventLoginFailures, Count: 1}, {Kind: notifier.EventPortOpened, Count: 1}}) ||
		len(rep.Recent) != 2 || rep.Recent[0].Address != "192.0.2.7" || rep.Recent[1].Detail != "tcp/8080" {
		t.Fatalf("anomalies %+v recent %+v", rep.Anomalies, rep.Recent)
	}
}

func TestSecurityReportHoldsBansUpdatesAndNotes(t *testing.T) {
	rep := dailyReport(t)
	if len(rep.Bans) != 2 || rep.Bans[0].Tool != "fail2ban" || rep.Bans[0].Count != 2 || rep.Bans[0].Begun != 3 || !slices.Equal(rep.Bans[0].Addresses, []string{"198.51.100.4", "2001:db8::5"}) ||
		rep.Bans[1].Tool != "crowdsec" || rep.Bans[1].State != notifier.BanNotInstalled {
		t.Fatalf("bans %+v", rep.Bans)
	}
	if got := rep.Bans[0]; !slices.Equal(got.Jails, []notifier.SecurityBanGroup{{Name: "sshd", Count: 2}, {Name: "recidive", Count: 1}}) ||
		!slices.Equal(got.Origins, []notifier.SecurityBanGroup{{Name: "198.51.100.0/24", Count: 1}, {Name: "2001:db8::/48", Count: 1}}) {
		t.Fatalf("groups %+v", got)
	}
	if rep.Updates == nil || *rep.Updates != (notifier.SecurityUpdates{Pending: 3, Security: 2, RebootRequired: true}) {
		t.Fatalf("updates %+v", rep.Updates)
	}
	if !slices.Equal(rep.Notes, []string{"the updates could not be read"}) {
		t.Fatalf("notes %q", rep.Notes)
	}
}

func TestSecurityReportNotesWhatItCouldNotRead(t *testing.T) {
	r, ctx := newAssessRig(), context.Background()
	a := r.assessor(t)
	r.bansErr = errors.New("the root helper does not answer")
	r.bans = control.SoftwareBansResult{Tools: []control.SoftwareBanTool{{Tool: "crowdsec", State: control.BanStateVaultLocked}}, Truncated: true}
	r.updErr = errors.New("apt failed")
	rep := a.reports(ctx, reportPeriods[1:])[0]
	if rep.Period != notifier.ReportWeekly || rep.Updates != nil || len(rep.Bans) != 0 {
		t.Fatalf("report %+v", rep)
	}
	want := []string{"the bans of fail2ban could not be read through the root helper", "the bans of crowdsec could not be read: vault-locked",
		"the list of blocked addresses is not complete", "the pending updates could not be read"}
	if !slices.Equal(rep.Notes, want) {
		t.Fatalf("notes %q", rep.Notes)
	}
	r.updErr, r.updates = nil, pkgmgr.Overview{}
	if rep := a.reports(ctx, reportPeriods[1:])[0]; rep.Updates != nil || !slices.Contains(rep.Notes, "qhost does not know the package manager of this host, so the pending updates are not listed") {
		t.Fatalf("unknown package manager: %+v", rep)
	}
}

func TestSecurityReportNamesEachNoteOnce(t *testing.T) {
	r, ctx := newAssessRig(), context.Background()
	a := r.assessor(t)
	off := "no firewall is on, see the check firewall"
	r.checks = append(r.checks, assess.Check{ID: "ports.a", State: assess.StateUnavailable, Note: off},
		assess.Check{ID: "updates", State: assess.StateUnavailable, Note: "the updates could not be read"},
		assess.Check{ID: "ports.b", State: assess.StateUnavailable, Note: off})
	r.notes = []string{"the updates could not be read", "a note of the assessment"}
	r.updErr = errors.New("apt failed")
	want := []string{off, "the updates could not be read", "a note of the assessment", "the pending updates could not be read"}
	for _, rep := range a.reports(ctx, reportPeriods) {
		if !slices.Equal(rep.Notes, want) {
			t.Fatalf("%s notes %q", rep.Period, rep.Notes)
		}
	}
}

type fixedClock struct{ at time.Time }

func (c fixedClock) Now() time.Time                       { return c.at }
func (fixedClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

func TestSecurityReportWaitsForTheHeavyTaskBeforeIt(t *testing.T) {
	r := newAssessRig()
	thursday := monday.Add(3 * 24 * time.Hour)
	// The line has a name of its own, and its clock stands at the time of the report, inside the slot.
	r.line = &heavy.Line{Name: "qhost-heavy-report-test-" + strconv.FormatUint(rand.Uint64(), 36), Poll: 5 * time.Millisecond, Clock: fixedClock{thursday}}
	a := r.assessor(t)
	r.expectReports(t, a)
	backup, err := r.line.Take(context.Background(), heavy.Backup, testwait.Deadline(time.Minute), nil)
	if err != nil || !backup.Held() {
		t.Fatalf("backup turn %+v, %v", backup, err)
	}
	defer backup.Release()
	var released, early atomic.Bool
	r.onAssess = func() { early.Store(early.Load() || !released.Load()) }
	r.now = thursday
	done := make(chan struct{})
	go func() { a.reportDue(context.Background()); close(done) }()
	time.Sleep(50 * time.Millisecond)
	released.Store(true)
	backup.Release()
	testwait.Until(t, time.Minute, "the report", func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	})
	if early.Load() {
		t.Fatal("the report was made while the backup held the line")
	}
	if p := periods(r.take()); !slices.Equal(p, []string{notifier.ReportDaily}) {
		t.Fatalf("reports %v", p)
	}
}

func TestSecurityReportListsAnAcceptedFindingAsFixedOnlyWhenItIsGone(t *testing.T) {
	r, ctx := newAssessRig(), context.Background()
	a := r.assessor(t)
	a.assess(ctx)
	r.now, r.findings = r.now.Add(assessInterval), []assess.Finding{finding("ssh.password", assess.Critical)}
	a.assess(ctx)
	r.expectTypes(t, notifier.EventSecurityAlert)
	r.now, r.findings, r.accepted = r.now.Add(assessInterval), nil, []assess.Finding{finding("ssh.password", assess.Critical)}
	if rep := a.reports(ctx, reportPeriods[:1])[0]; len(rep.Fixed) != 0 || len(rep.New) != 1 {
		t.Fatalf("accepted: new %+v fixed %+v", rep.New, rep.Fixed)
	}
	r.now, r.accepted = r.now.Add(assessInterval), nil
	if rep := a.reports(ctx, reportPeriods[:1])[0]; len(rep.Fixed) != 1 || rep.Fixed[0].ID != "ssh.password" {
		t.Fatalf("gone: fixed %+v", rep.Fixed)
	}
	r.expectTypes(t)
}
