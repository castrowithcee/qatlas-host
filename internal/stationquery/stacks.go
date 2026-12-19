package stationquery

import (
	"bufio"
	"encoding/json"
	"io"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// askStacks asks for the stacks of the host as the last question of the session, since the host waits up to
// controlserve.StacksTimeout for its deploy services: when that runs into the limit of the query, the other readings
// stand, and only this one is unavailable. Whatever is wrong with the answer does the same.
func askStacks(in io.Writer, br *bufio.Reader, res *Result) {
	raw, err := roundTrip(in, br, control.StationStacksCommand)
	if err != nil || raw == nil {
		return
	}
	var s control.StationStacksResult
	if json.Unmarshal(raw, &s) == nil && br.Buffered() == 0 {
		res.Stacks = Reading[control.StationStacksResult]{Available: true, Value: s.CheckedHost()}
	}
}
