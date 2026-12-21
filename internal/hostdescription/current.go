package hostdescription

import (
	"context"
	"time"
)

// CollectCurrent reads what a comparison with another host needs of this one: system, hardware, software, access,
// network and qhost, without the history of the load and the size of the saved paths, which take long and say nothing
// about what this host can hold. Needs is empty.
func (h Host) CollectCurrent(ctx context.Context) Description {
	ctx, cancel := context.WithTimeout(ctx, h.Limits.Total)
	defer cancel()
	c := &collector{ctx: ctx, limit: h.Limits.Value, missing: []Unavailable{}}
	d := Description{Format: Format, Created: h.Now().UTC().Truncate(time.Second)}
	h.system(c, &d.System)
	h.hardware(c, &d.Hardware)
	h.software(c, &d.Software)
	h.access(c, &d.Access)
	h.network(c, &d.Network)
	h.qhost(c, &d.Qhost)
	d.Unavailable = c.missing
	return d
}
