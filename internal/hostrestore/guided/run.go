package guided

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
)

// Run is a step that runs its change. A nil Run belongs to a restore that nobody guides and records nothing.
type Run struct {
	g    Guide
	step ID
	free func()
}

// Begin records that the action of a step runs now. It returns nil when no guided restore from this snapshot has
// started. The caller ends the run with Finish or Fail; a run that ends with neither counts as cut off.
func (g Guide) Begin(action, target, snapshot string, choice hostrestore.Selection) (*Run, error) {
	step, ok := byAction(action)
	st := g.store()
	if !ok {
		return nil, nil
	}
	if p, err := st.load(); err != nil || p == nil || p.Target != target || !sameSnapshot(p.Snapshot, snapshot) {
		return nil, err
	}
	dir, err := st.open(true)
	if err != nil {
		return nil, err
	}
	free, err := hold(dir, runLock)
	_ = dir.Close()
	if err != nil {
		return nil, err
	}
	err = st.edit(func(p *progress) (*progress, error) {
		if p == nil {
			return nil, ErrNotStarted
		}
		j, err := g.Journal()
		if err != nil {
			return nil, err
		}
		// This run holds the lock, so any other one that is noted was cut off.
		if err := p.settle(j, false, g.Now()); err != nil {
			return nil, err
		}
		r := &record{State: Running, Choice: choice, Started: g.Now().UTC()}
		if old := p.Steps[step.ID]; old != nil && old.State == Waiting {
			r.Entries = old.Entries
		}
		p.Steps[step.ID] = r
		return p, nil
	})
	if err != nil {
		free()
		return nil, err
	}
	return &Run{g: g, step: step.ID, free: free}, nil
}

// Finish records a change that stands, or that nothing was left to do when the entry is empty, with the result of each
// entry.
func (r *Run) Finish(e hostchange.Entry, entries []hostrestore.Entry, results []hostrestore.Result) error {
	return r.end(func(rec *record) {
		rec.State = Done
		if e.ID != "" {
			rec.Entries = append(rec.Entries, e.ID)
		}
		if len(rec.Entries) > 0 && (!e.RevertAt.IsZero() || e.ID == "") {
			rec.State = Waiting
		}
		rec.Counts, rec.Results = r.g.short(hostrestore.Chosen(entries), results)
	}, e.ID != "")
}

// Fail records why the step did not come through.
func (r *Run) Fail(why string) error {
	return r.end(func(rec *record) { rec.State, rec.Error, rec.Again = Failed, r.g.clean(why), true }, true)
}

func (r *Run) end(set func(*record), changed bool) error {
	if r == nil {
		return nil
	}
	defer r.free()
	return r.g.store().edit(func(p *progress) (*progress, error) {
		if p == nil || p.Steps[r.step] == nil || p.Steps[r.step].State != Running {
			return nil, ErrNotStarted
		}
		rec := p.Steps[r.step]
		set(rec)
		rec.Ended = r.g.Now().UTC()
		if changed {
			p.Boot = r.g.BootID
		}
		return p, nil
	})
}

// short counts the results and keeps those that fit, the missed ones first when they do not all.
func (g Guide) short(chosen []string, results []hostrestore.Result) (Counts, []Result) {
	take := map[string]bool{}
	for _, id := range chosen {
		take[id] = true
	}
	var n Counts
	out := make([]Result, len(results))
	missed := func(r Result) bool { return r.Chosen && r.Status == hostchange.RestoreSkipped }
	for i, r := range results {
		r.ID, r.Kind, r.Name, r.Reason = g.clean(r.ID), g.clean(r.Kind), g.clean(r.Name), g.clean(r.Reason)
		out[i] = Result{Result: r, Chosen: take[results[i].ID]}
		switch r.Status {
		case hostchange.RestoreApplied:
			n.Applied++
		case hostchange.RestorePresent:
			n.Present++
		default:
			n.Skipped++
		}
		if missed(out[i]) {
			n.Missed++
		}
	}
	if len(out) > maxResults {
		slices.SortStableFunc(out, func(a, b Result) int {
			switch {
			case missed(a) == missed(b):
				return 0
			case missed(a):
				return -1
			}
			return 1
		})
		out = out[:maxResults]
	}
	return n, out
}

var userinfo = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://)[^/@\s'"]*@`)

// clean makes a text safe to keep and to show: one line, without the secrets of the run and the login of a URL.
func (g Guide) clean(s string) string {
	if g.Scrub != nil {
		s = g.Scrub(s)
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, strings.ToValidUTF8(s, " "))
	s = strings.Join(strings.Fields(userinfo.ReplaceAllString(s, "$1")), " ")
	if r := []rune(s); len(r) > maxText {
		s = string(r[:maxText]) + "..."
	}
	return s
}
