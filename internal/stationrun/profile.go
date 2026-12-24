package stationrun

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/host/profilehost"
	"github.com/castrowithcee/qatlas-host/internal/host/profileoffer"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationrecords"
)

// checkProfile holds the text beside an order to it: only an order for a profile has one, and its arguments, which the
// signature covers, name the checksum. Nothing looks at a text that is not the signed one.
func checkProfile(o stationorder.Order, text []byte) error {
	invalid := func(why string) error { return fmt.Errorf("%w: %s", &Error{control.CodeOrderInvalid}, why) }
	if o.Action != hostchange.ActionProfileReceive {
		if len(text) > 0 {
			return invalid("an order for " + o.Action + " comes with a profile")
		}
		return nil
	}
	if len(o.Args) != 2 || !slices.Equal(o.Args, control.StationProfileOrderArgs(o.Args[0], string(text))) {
		return invalid("the profile is not the one the station signed")
	}
	layer, err := profile.ParseLayer(o.Args[0])
	if err == nil {
		err = profile.CheckForeign(layer, string(text))
	}
	if err != nil {
		return invalid(err.Error())
	}
	return nil
}

// directProfile lets no profile in while a change of the host waits for its confirmation: the comparison would take for
// the state of the host what may be taken back.
func directProfile(_ context.Context, r *Runner, args []string) ([]string, time.Duration, error) {
	journal, err := r.Journal()
	if err != nil {
		return nil, 0, err
	}
	entries, err := journal.List()
	if err != nil {
		return nil, 0, err
	}
	if i := slices.IndexFunc(entries, hostchange.Entry.RevertOpen); i >= 0 {
		return nil, 0, fmt.Errorf("%w: the change %s waits for its confirmation", &Error{control.CodeOrderBusy}, entries[i].ID)
	}
	return args, minGap, nil
}

// carryOutProfile is carryOut for an order for a profile. The order is done when the profile is assigned and every change
// that needs no approval was made; what waits for one stands in the record.
func (r *Runner) carryOutProfile(ctx context.Context, changes *hostchange.Runner, c *stationrecords.Claimed, text []byte) {
	assigned, err := r.assign(ctx, changes, &c.Rec, text)
	state := stateFailed
	switch {
	case err == nil:
		state = stateDone
	case ctx.Err() != nil:
		state = stateUnclear
	case c.Rec.Profile == nil:
		c.Rec.Reason = reasonOf(err)
	}
	r.logf("order of the control station %s: %s %q: %s, journal entry %q", c.Rec.Station, c.Rec.Action, c.Rec.Args, state, assigned.ID)
	if p := c.Rec.Profile; p != nil {
		r.logf("order of the control station %s: %d changes made, %d wait for an approval, %d differences stay", c.Rec.Station, p.Aligned, p.Waiting, p.Open)
	}
	if err != nil {
		r.logf("order of the control station %s: error %v", c.Rec.Station, err)
	}
	r.finish(c, state, assigned)
}

// assign gives the layer of rec the profile text and then makes the changes that match the host and need no approval. Once
// the profile is assigned, rec tells what became of the differences. An error means that not all of that was done.
func (r *Runner) assign(ctx context.Context, changes *hostchange.Runner, rec *stationrecords.Record, text []byte) (assigned hostchange.Entry, err error) {
	// The comparison comes first, so that a profile that does not fit those of the other layers changes nothing.
	p, err := profileoffer.Look(ctx, r.Profile, profileoffer.Offer{Station: rec.Station, Layer: profile.Layer(rec.Args[0]), Profile: string(text)})
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return hostchange.Entry{}, err
	}
	res, err := changes.ApplyHeld(ctx, p.Assign.Action, p.Assign.Args, text)
	if err == nil && res.Entry.Result != hostchange.ResultApplied {
		err = errors.New("the profile was not assigned: " + res.Entry.Error)
	}
	if err != nil {
		return res.Entry, err
	}
	direct, waiting := p.Split()
	steps := make([]profile.Step, len(direct))
	for i, c := range direct {
		steps[i] = c.Step
	}
	run := &ProfileRun{}
	for _, s := range profilehost.RunStepsHeld(ctx, changes, steps) {
		run.Steps = append(run.Steps, ProfileStep{Action: s.Step.Action, JournalID: s.Entry.ID, Result: s.Result})
		if s.Result == hostchange.ResultApplied {
			run.Aligned++
		} else {
			err = fmt.Errorf("%s: %s", s.Step.Action, s.Problem)
		}
	}
	run.Waiting, run.Open = len(waiting), len(steps)-run.Aligned+len(p.Open)
	rec.Profile = run
	if err == nil && len(run.Steps) < len(steps) {
		err = errors.New("the run was broken off")
	}
	return res.Entry, err
}
