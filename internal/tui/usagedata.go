package tui

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/usagehistory"
)

// The keys of the series of a reading; a file system and a GPU add their name.
const (
	seriesDisk     = "disk:"
	seriesGPU      = "gpu:"
	seriesReceived = "received"
	seriesSent     = "sent"
)

// usageLiveKeep is how many live readings the page keeps: 20 minutes at the tick of the usage line.
const usageLiveKeep = 600

// usageReading is one measurement of the host: values and the sizes they are measured against, by series.
type usageReading struct {
	values map[string]float64
	totals map[string]float64
	cores  int
}

func newReading() usageReading {
	return usageReading{values: map[string]float64{}, totals: map[string]float64{}}
}

func (r usageReading) size(key string, used, total uint64) {
	if total > 0 {
		r.values[key], r.totals[key] = float64(used), float64(total)
	}
}

func (p *usagePage) record(r usageReading) {
	p.live = append(p.live, r)
	p.live = p.live[max(len(p.live)-usageLiveKeep, 0):]
}

// readingOfSnapshot maps the own measurement, which has no load and only the root file system.
func readingOfSnapshot(s hostmetrics.Snapshot) usageReading {
	r := newReading()
	if s.CPU.Available {
		r.values["cpu"] = s.CPU.Percent
	}
	if s.Memory.Available {
		r.size("memory", s.Memory.Used, s.Memory.Total)
	}
	if s.Swap.Available {
		r.size("swap", s.Swap.Used, s.Swap.Total)
	}
	for _, f := range s.Filesystems {
		if f.Available {
			r.size(seriesDisk+f.Path, f.Used, f.Total)
		}
	}
	for _, g := range s.GPUs {
		if g.Utilization.Available {
			r.values[seriesGPU+g.Name] = g.Utilization.Percent
		}
	}
	if s.Network.Available {
		r.values[seriesReceived], r.values[seriesSent] = s.Network.ReceivedPerSecond, s.Network.SentPerSecond
	}
	return r
}

// readingOfResult maps a measurement of the host service.
func readingOfResult(res control.HostUsageResult) usageReading {
	r := newReading()
	r.cores = res.Cores
	if res.CPUPercent != nil {
		r.values["cpu"] = *res.CPUPercent
	}
	if res.Load != nil {
		r.values[metricLoad] = res.Load.One
	}
	if res.Memory != nil {
		r.size("memory", res.Memory.UsedBytes, res.Memory.TotalBytes)
	}
	if res.Swap != nil {
		r.size("swap", res.Swap.UsedBytes, res.Swap.TotalBytes)
	}
	for _, f := range res.Filesystems {
		r.size(seriesDisk+f.Mount, f.UsedBytes, f.TotalBytes)
	}
	for _, g := range res.GPUs {
		if g.UtilizationPercent != nil {
			r.values[seriesGPU+g.Name] = *g.UtilizationPercent
		}
	}
	if n := res.Network; n != nil {
		r.values[seriesReceived], r.values[seriesSent] = n.ReceivedBytesPerSecond, n.SentBytesPerSecond
	}
	return r
}

// usageCurve is a series resampled to the columns of a chart, oldest first; a gap is NaN.
type usageCurve struct {
	values []float64
	peak   float64 // the highest stored value, NaN without one
}

// liveCurve is the last columns readings of key, the newest at the right.
func liveCurve(live []usageReading, key string, columns int) usageCurve {
	c := emptyCurve(columns)
	for i := range min(columns, len(live)) {
		if v, ok := live[len(live)-1-i].values[key]; ok {
			c.values[columns-1-i] = v
			c.peak = highest(c.peak, v)
		}
	}
	return c
}

func emptyCurve(columns int) usageCurve {
	c := usageCurve{values: make([]float64, columns), peak: math.NaN()}
	for i := range c.values {
		c.values[i] = math.NaN()
	}
	return c
}

func highest(a, b float64) float64 {
	if math.IsNaN(a) || b > a {
		return b
	}
	return a
}

// historyStep is the time between two stored points of a resolution.
func historyStep(resolution string) time.Duration {
	switch resolution {
	case usagehistory.ResolutionMinute:
		return time.Minute
	case usagehistory.ResolutionHour:
		return time.Hour
	}
	return usagehistory.RawInterval
}

// historyKey is the key of a series of the history, empty for one the page does not know.
func historyKey(s control.HostUsageSeries) string {
	switch s.Metric {
	case "cpu_percent":
		return "cpu"
	case "load_one":
		return metricLoad
	case "memory_used_bytes":
		return "memory"
	case "swap_used_bytes":
		return "swap"
	case usagehistory.MetricFilesystem:
		return seriesDisk + s.Mount
	}
	return ""
}

func historySeries(res *control.HostUsageHistoryResult, key string) (control.HostUsageSeries, bool) {
	if i := slices.IndexFunc(res.Series, func(s control.HostUsageSeries) bool { return historyKey(s) == key }); i >= 0 {
		return res.Series[i], true
	}
	return control.HostUsageSeries{}, false
}

// historyCurve spreads the points of key over columns of equal time from From to To. A column without a point
// repeats the last one while it is no older than two steps of the resolution, so only real gaps stay blank.
func historyCurve(res *control.HostUsageHistoryResult, key string, columns int) usageCurve {
	c := emptyCurve(columns)
	s, ok := historySeries(res, key)
	span := res.To.Sub(res.From)
	if !ok || span <= 0 || columns <= 0 {
		return c
	}
	hold, next, last := 2*historyStep(res.Resolution), 0, -1
	for i := range columns {
		from := res.From.Add(span * time.Duration(i) / time.Duration(columns))
		end := res.From.Add(span * time.Duration(i+1) / time.Duration(columns))
		sum, n := 0.0, 0
		for ; next < len(s.Points) && s.Points[next].Time < end.Unix(); next++ {
			mean, peak, ok := pointValues(s.Points[next])
			if !ok || s.Points[next].Time < from.Unix() {
				continue
			}
			sum, n, last, c.peak = sum+mean, n+1, next, highest(c.peak, peak)
		}
		switch {
		case n > 0:
			c.values[i] = sum / float64(n)
		case last >= 0 && end.Sub(time.Unix(s.Points[last].Time, 0)) <= hold:
			c.values[i], _, _ = pointValues(s.Points[last])
		}
	}
	return c
}

func pointValues(p control.HostUsagePoint) (mean, peak float64, ok bool) {
	switch {
	case p.Value != nil:
		return *p.Value, *p.Value, true
	case p.Mean != nil && p.Max != nil:
		return *p.Mean, *p.Max, true
	}
	return 0, 0, false
}

// seriesNames are the names behind prefix in the live readings and the history, sorted.
func (p *usagePage) seriesNames(prefix string) []string {
	var names []string
	add := func(key string) {
		if name, ok := strings.CutPrefix(key, prefix); ok && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	for _, r := range p.live {
		for key := range r.values {
			add(key)
		}
	}
	if p.res != nil {
		for _, s := range p.res.Series {
			add(historyKey(s))
		}
	}
	slices.Sort(names)
	return names
}

// latest is the newest live reading, empty without one.
func (p *usagePage) latest() usageReading {
	if len(p.live) == 0 {
		return newReading()
	}
	return p.live[len(p.live)-1]
}
