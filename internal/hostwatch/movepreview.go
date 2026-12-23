package hostwatch

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// MovePreview asks the host of p what a preview of a move needs; see stationquery.MovePreview.
func (w *Watch) MovePreview(p pairings.Pairing, calls []control.StationMovePreviewArgs, target bool) (stationquery.MoveAnswers, error) {
	keys, err := w.keys()
	if err != nil {
		return stationquery.MoveAnswers{}, err
	}
	return stationquery.MovePreview(w.ctx, p, keys, calls, target)
}
