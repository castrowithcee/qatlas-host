package backupcompare

import (
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

// Record is what a snapshot holds that tells about its server, as bytes: the file of the description, the record of the
// rootless engines and the machine ID. A part the snapshot lacks is empty. All of it is foreign input.
type Record struct {
	Description, Engines []byte
	MachineID            string
}

// NewInput checks what the snapshot holds and joins it with the description of this server. A description that fails
// Parse is left out and named as the problem; a record of the engines that fails to parse is left out silently, since
// it only adds a hint.
func NewInput(rec Record, here hostdescription.Description) Input {
	in := Input{Here: here}
	if rec.MachineID != "" {
		in.Readable.OriginID = hostdescription.OriginID(rec.MachineID)
	}
	if rec.Engines != nil {
		if e, err := backuprun.ParseEngines(rec.Engines); err == nil {
			for _, en := range e.Engines {
				in.Readable.RootlessEngines = append(in.Readable.RootlessEngines, en.User)
			}
		}
	}
	if rec.Description != nil {
		if d, err := Parse(rec.Description); err != nil {
			in.Problem = err
		} else {
			in.Old = &d
		}
	}
	return in
}
