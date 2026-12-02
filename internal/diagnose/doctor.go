package diagnose

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-kit/output"
)

// PartDoctor is the part with the report of 'qhost doctor'.
const PartDoctor = "doctor"

// DoctorRun runs the checks of the doctor, reading only, and returns its report. The doctor masks secrets in it.
type DoctorRun func(ctx context.Context) (output.Result, error)

// doctor holds the report as 'qhost doctor --output json' shows it, and as the table.
func (c *collector) doctor() Part {
	p := Part{Name: PartDoctor, Data: []any{}}
	if c.o.Doctor == nil {
		p.Err = "the doctor is not available"
		return p
	}
	res, err := c.o.Doctor(c.ctx)
	if err != nil {
		p.Err = reason(err)
		return p
	}
	var raw, table bytes.Buffer
	if err := output.Encode(&raw, output.FormatJSON, res); err != nil {
		p.Err = reason(err)
		return p
	}
	if err := output.Encode(&table, output.FormatTable, res); err != nil {
		p.Err = reason(err)
		return p
	}
	p.Data, p.Text = json.RawMessage(raw.Bytes()), table.String()
	return p
}
