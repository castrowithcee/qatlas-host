package hostwatch

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// Handover asks the host of p a question about a handover, as stationquery.Handover. The error is the one of that, for
// HandoverError, or a *control.Error of this station.
func (w *Watch) Handover(p pairings.Pairing, question string, call control.StationHandoverCall) (control.StationHandover, error) {
	keys, err := w.keys()
	if err != nil {
		return control.StationHandover{}, err
	}
	return stationquery.Handover(w.ctx, p, keys, question, call)
}

// TransferHandover runs t until it ends or cancel is called, and calls done with its error as the last thing. The work
// ends with the station. It stops as well when the purpose area control is switched off, at its next login.
func (w *Watch) TransferHandover(t stationquery.HandoverTransfer, done func(error)) (cancel func()) {
	t.Keys = func() (pairings.Keys, error) {
		if !w.AreaOn() {
			return pairings.Keys{}, errAreaOff()
		}
		return w.keys()
	}
	ctx, stop := context.WithCancel(w.ctx)
	w.wg.Go(func() {
		defer stop()
		done(t.Run(ctx))
	})
	return stop
}

// Allowed refuses a command while the purpose area control is off.
func (w *Watch) Allowed() error {
	if !w.AreaOn() {
		return errAreaOff()
	}
	return nil
}

func errAreaOff() *control.Error {
	return control.NewError(control.CodeControlAreaOff, "the purpose area control is off on this host")
}

// HandoverError is the answer for err of a question about a handover, which what names, nil for nil.
func HandoverError(p pairings.Pairing, err error, what string) error {
	var e *stationquery.ProposalError
	if !errors.As(err, &e) {
		return err
	}
	name := stationquery.Name(p)
	switch e.Reason {
	case stationquery.ReasonUnsupported:
		return control.NewError(control.CodeCoupledUnsupported, "the version of qhost on "+name+" takes no handovers of stacks")
	case stationquery.ReasonUnclear:
		return control.NewError(control.CodeCoupledUnclear, what+" was sent to "+name+", but no valid answer came back, so it may have arrived")
	case stationquery.ReasonChanged:
		return control.NewError(control.CodeCoupledInvalid, name+" names another size or checksum of the archive than before, so nothing more is sent")
	case stationquery.ReasonRefused:
		// The own text of the code, since the one of the host is not trusted.
		if text, ok := control.StationHandoverText(e.Code); ok {
			return control.NewError(control.CodeCoupledRefused, name+" refused "+what+": "+text+" ("+e.Code+")")
		}
	}
	return proposalError(p, err, what)
}
