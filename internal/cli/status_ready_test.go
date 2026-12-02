package cli

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestStatusShowsANotReadyStackInJSONAndTable(t *testing.T) {
	since := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	e := control.EngineStatus{Stacks: []control.StackStatus{
		{Name: "web-stack", Source: "srv", Deployed: strings.Repeat("a", 40), NotReady: &control.HoldInfo{Since: since}},
		{Name: "ok-stack", Source: "srv", Deployed: strings.Repeat("b", 40)},
	}}
	fields := engineFields(control.EngineSystem, e)
	for _, format := range []output.Format{output.FormatJSON, output.FormatTable} {
		var buf bytes.Buffer
		if err := output.Encode(&buf, format, output.Object{Fields: fields}); err != nil {
			t.Fatal(err)
		}
		// The table writes the names in capitals.
		got := strings.ToLower(buf.String())
		if !strings.Contains(got, "stack.web-stack.not_ready") || !strings.Contains(got, "since 2026-03-04t05:06:07z") {
			t.Errorf("%s output lacks the not-ready stack: %s", format, got)
		}
		if strings.Contains(got, "stack.ok-stack.not_ready") {
			t.Errorf("%s output marks a ready stack: %s", format, got)
		}
	}
}
