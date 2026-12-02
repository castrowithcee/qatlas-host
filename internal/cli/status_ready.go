package cli

import (
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// notReadyFields is the field of a stack whose HTTP check does not pass; a ready stack has none.
func notReadyFields(p string, s control.StackStatus) []output.Field {
	if s.NotReady == nil {
		return nil
	}
	return []output.Field{{Name: p + "not_ready", Value: "since " + s.NotReady.Since.UTC().Format(time.RFC3339)}}
}
