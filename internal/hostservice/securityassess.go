package hostservice

import (
	"context"
	"log/slog"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/security/assess"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

const (
	// assessInterval is the time between two assessments. An assessment reads the package manager and the firewall,
	// so it runs less often than the watch; a finding is a state that lasts, not an event to catch at once.
	assessInterval = 15 * time.Minute
	// assessTimeout bounds one assessment, so a program that hangs does not stop the alerts and the report.
	assessTimeout = 2 * time.Minute
	// reportTick is how often the time of the report is checked; the schedule has whole minutes.
	reportTick = time.Minute
	// baselineFindings is the meta key set after the first assessment, which reports nothing: the findings a host
	// has when the assessment starts to run in the service are no news, and the report counts them.
	baselineFindings = "baseline.findings"
)

// securityAssessor runs the security assessment in the host service: it stores the open findings and the score,
// alerts on a new open finding and sends the security report at its time. One goroutine drives it.
type securityAssessor struct {
	store  *securitystore.Store
	hooks  securityHooks
	now    func() time.Time
	submit func(notifier.Event) bool
	log    *slog.Logger
	warned map[string]bool
	// assessed is when the last assessment ran.
	assessed time.Time
}

func (a *securityAssessor) warn(key, msg string, err error) { warnOnce(a.log, a.warned, key, msg, err) }

// assessHost assesses the host without root and without the containers, which the host service does not read.
func (s *server) assessHost(ctx context.Context) assess.Report {
	env := assess.SystemEnv(func(ctx context.Context) firewall.Report {
		return firewall.Read(ctx, firewall.SystemEnv(), nil)
	})
	env.Bans = func(ctx context.Context) (int, error) {
		res, err := s.readBans(ctx)
		return len(res.Bans), err
	}
	return assess.Run(ctx, env)
}

func (a *securityAssessor) run(ctx context.Context) {
	a.assess(ctx)
	a.reportDue(ctx)
	t := time.NewTicker(reportTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if a.now().Sub(a.assessed) >= assessInterval {
			a.assess(ctx)
		}
		a.reportDue(ctx)
	}
}

// assess makes an assessment, stores it and sends an event for each finding that is open now and was not before:
// a critical one as an alert, any other as a finding to collect. Accepted findings are not open, so they never
// raise one. It returns the assessment.
func (a *securityAssessor) assess(ctx context.Context) assess.Report {
	actx, cancel := context.WithTimeout(ctx, assessTimeout)
	r := a.hooks.Assess(actx)
	cancel()
	now := a.now()
	a.assessed = now
	open := make([]securitystore.Finding, 0, len(r.Findings))
	for _, f := range r.Findings {
		open = append(open, securitystore.Finding{ID: f.ID, Check: f.Check, Urgency: string(f.Urgency), Subject: f.Subject, Why: f.Why})
	}
	accepted := make([]string, 0, len(r.Accepted))
	for _, f := range r.Accepted {
		accepted = append(accepted, f.ID)
	}
	var checked []string
	for _, c := range r.Checks {
		if c.State == assess.StateOK || c.State == assess.StateFindings {
			checked = append(checked, c.ID)
		}
	}
	// A store that cannot be read counts as having the baseline, as in the watch.
	_, baselined, err := a.store.Meta(ctx, baselineFindings)
	a.warn("store", "the security store cannot be read", err)
	baselined = baselined || err != nil
	opened, _, err := a.store.Assessed(ctx, now, r.Score, open, accepted, checked)
	a.warn("store", "the security store cannot be written", err)
	if err != nil {
		return r
	}
	if !baselined {
		a.warn("store", "the security store cannot be written", a.store.SetMeta(ctx, baselineFindings, 1))
		return r
	}
	for _, f := range opened {
		typ := notifier.EventSecurityFinding
		if f.Urgency == string(assess.Critical) {
			typ = notifier.EventSecurityAlert
		}
		if a.submit != nil {
			a.submit(notifier.Event{Type: typ, Time: f.FirstSeen,
				Issue: &notifier.SecurityFinding{ID: f.ID, Subject: f.Subject, Urgency: f.Urgency, Why: f.Why}})
		}
	}
	return r
}
