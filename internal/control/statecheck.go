package control

import (
	"errors"
	"io/fs"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// StateCheckCommand reads the stored state of the service that answers and returns what this version refuses of it.
// It returns only file names, format numbers and the kind of finding, never file content.
const StateCheckCommand = "state.check"

// The kinds of a StateRefusal.
const (
	// StateRefusalFormat is a file whose format number this version does not read, or that has none.
	StateRefusalFormat = "format"
	// StateRefusalDamaged is a file that holds no JSON object.
	StateRefusalDamaged = "damaged"
	// StateRefusalUnreadable is a file that cannot be read; Reason is the error of the system.
	StateRefusalUnreadable = "unreadable"
	// StateRefusalOther is a refusal of another kind; Reason is its text.
	StateRefusalOther = "other"
)

// StateRefusal is one stored file that the service refuses. Found, Present, Field and Expected are set for
// StateRefusalFormat only.
type StateRefusal struct {
	File     string `json:"file,omitempty"`
	Kind     string `json:"kind"`
	Field    string `json:"field,omitempty"`
	Found    int    `json:"found,omitempty"`
	Present  bool   `json:"present,omitempty"`
	Expected int    `json:"expected,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// StateCheckResult answers StateCheckCommand; Refusals is empty when the state is fine.
type StateCheckResult struct {
	Refusals []StateRefusal `json:"refusals"`
}

// RefusalOf describes a refusal of a state check for the wire: file, format numbers and kind, no content.
func RefusalOf(err error) StateRefusal {
	var fe *formatnum.Error
	var de *formatnum.DamagedError
	var pe *fs.PathError
	switch {
	case errors.As(err, &fe):
		return StateRefusal{File: fe.File, Kind: StateRefusalFormat, Field: fe.Field, Found: fe.Found,
			Present: fe.Present, Expected: fe.Expected}
	case errors.As(err, &de):
		return StateRefusal{File: de.File, Kind: StateRefusalDamaged}
	case errors.As(err, &pe):
		return StateRefusal{File: pe.Path, Kind: StateRefusalUnreadable, Reason: pe.Err.Error()}
	}
	return StateRefusal{Kind: StateRefusalOther, Reason: err.Error()}
}
