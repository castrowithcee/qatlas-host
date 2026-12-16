package tui

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-kit/i18n"
)

// The stored history of the fake backends by backend, and the arguments of each read; the fake struct stays as it is.
var fakeStats = struct {
	sync.Mutex
	res   map[*fakeBackend]control.ContainerStatsResult
	err   map[*fakeBackend]error
	calls map[*fakeBackend][]control.ContainerStatsArgs
}{res: map[*fakeBackend]control.ContainerStatsResult{}, err: map[*fakeBackend]error{}, calls: map[*fakeBackend][]control.ContainerStatsArgs{}}

func (f *fakeBackend) ContainerStats(_ context.Context, a control.ContainerStatsArgs) (control.ContainerStatsResult, error) {
	fakeStats.Lock()
	defer fakeStats.Unlock()
	fakeStats.calls[f] = append(fakeStats.calls[f], a)
	res, ok := fakeStats.res[f]
	if !ok {
		return res, control.NewError(control.CodeInternal, "unknown command") // an older service
	}
	return res, fakeStats.err[f]
}

func statsCalls(b *fakeBackend) []control.ContainerStatsArgs {
	fakeStats.Lock()
	defer fakeStats.Unlock()
	return append([]control.ContainerStatsArgs(nil), fakeStats.calls[b]...)
}

func statsResult() control.ContainerStatsResult {
	oldest := at(28, 8, 0)
	return control.ContainerStatsResult{Stack: "demo-stack", From: at(23, 14, 30), To: at(30, 14, 30), Oldest: &oldest,
		Containers: []control.ContainerStats{
			{Name: "demo-stack-app-1", Samples: 4000,
				Memory: control.ResourceStats{Peak: 900 << 20, P95: 600 << 20, Limit: ptr(float64(1 << 30)), Utilization: ptr(87.9)},
				CPU:    control.ResourceStats{Peak: 130, P95: 40},
				Pids:   control.ResourceStats{Peak: 30, P95: 22, Limit: ptr(100.0), Utilization: ptr(30.0)}},
			{Name: "demo-stack-db-1", Samples: 4000, OOM: 3, OOMKills: 2, PidsRefused: 5, ThrottledPercent: ptr(12.0),
				Memory: control.ResourceStats{Peak: 300 << 20, P95: 250 << 20, Limit: ptr(float64(512 << 20)), Utilization: ptr(58.6)},
				CPU:    control.ResourceStats{Peak: 80, P95: 20, Limit: ptr(100.0), Utilization: ptr(80.0)},
				Pids:   control.ResourceStats{Peak: 12, P95: 10}},
		},
		Total: &control.ContainerTotal{
			Memory: control.ResourceStats{Peak: 1100 << 20, P95: 820 << 20},
			CPU:    control.ResourceStats{Peak: 170, P95: 55},
			Pids:   control.ResourceStats{Peak: 42, P95: 32}},
		UpperBound: true}
}

func statsBackend() *fakeBackend {
	b := containersBackend()
	fakeStats.Lock()
	fakeStats.res[b] = statsResult()
	fakeStats.Unlock()
	return b
}

func TestGoldenDetailStats(t *testing.T) {
	goldenScreens(t, "detail.stats", 50, statsBackend, "enter", "end", "pgup", "pgdown", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up", "up")
}

// The order of the groups follows the language, so the container is looked up by its name.
func TestGoldenContainerDetailStats(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range map[string][2]int{"narrow": {ctNarrow, ctNarrowRows}, "wide": {ctWide, ctWideRows}} {
			t.Run(name+"."+size, func(t *testing.T) {
				m := newTestModel(t, lang, statsBackend(), dim[0], dim[1])
				send(m, "go:containers")
				for i := 0; i < 12 && !markedRow(m.render(), "demo-stack-app-1"); i++ {
					send(m, "down")
				}
				send(m, "enter", "down", "down", "down", "down", "down", "down", "down", "down")
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, "containers.detail.stats."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

// The period starts at 7 days, the key steps through the four periods and reads again for each.
func TestStatsPeriodKeyReadsTheNextPeriod(t *testing.T) {
	b := statsBackend()
	m := newTestModel(t, i18n.English, b, ctWide, 90)
	send(m, "enter")
	contains(t, m, "Resource use, last 7 days")
	var want []int64
	for _, d := range []int64{30, 90, 1, 7} {
		send(m, "W")
		want = append(want, d*86400)
		contains(t, m, "Resource use, last "+map[int64]string{30: "30 days", 90: "90 days", 1: "24 hours", 7: "7 days"}[d])
	}
	calls := statsCalls(b)
	if len(calls) != 5 || calls[0].Seconds != 7*86400 || calls[0].Stack != "demo-stack" {
		t.Fatalf("calls = %+v", calls)
	}
	for i, w := range want {
		if calls[i+1].Seconds != w {
			t.Fatalf("call %d asked %d seconds, want %d", i+1, calls[i+1].Seconds, w)
		}
	}
}

// The container detail shows its own values with the same period, and the stack section its total and a note
// that the data does not reach back and that the total is an upper limit.
func TestStatsTextsOfBothViews(t *testing.T) {
	m := newTestModel(t, i18n.English, statsBackend(), ctWide, 90)
	send(m, "enter")
	contains(t, m, "Whole stack", "Values since", "upper limit", "no limit", "limit 1.0 GiB, 88% used", "memory limit 3 times (2 processes ended)",
		"5 new processes refused", "held back")
}

// A service that cannot keep the history says so, an older one or any other failure shows no section.
func TestStatsNoMetricsAndOlderService(t *testing.T) {
	b := statsBackend()
	fakeStats.Lock()
	fakeStats.err[b] = control.NewError(control.CodeNoMetrics, "no database")
	fakeStats.Unlock()
	m := newTestModel(t, i18n.English, b, ctWide, 90)
	send(m, "enter")
	contains(t, m, "cannot be kept on this host", "Doctor")
	b = statsBackend()
	fakeStats.Lock()
	fakeStats.err[b] = control.NewError(control.CodeInternal, "unknown command")
	fakeStats.Unlock()
	m = newTestModel(t, i18n.English, b, ctWide, 90)
	send(m, "enter")
	if screen := m.render(); strings.Contains(screen, "Resource use") || strings.Contains(screen, "period") {
		t.Fatalf("section or key shown:\n%s", screen)
	}
}

// Without values the section says so in one sentence.
func TestStatsWithoutValues(t *testing.T) {
	b := statsBackend()
	fakeStats.Lock()
	fakeStats.res[b] = control.ContainerStatsResult{Stack: "demo-stack", From: at(23, 14, 30), To: at(30, 14, 30), Containers: []control.ContainerStats{}}
	fakeStats.Unlock()
	m := newTestModel(t, i18n.English, b, ctWide, 90)
	send(m, "enter")
	contains(t, m, "No values yet")
}

// A foreign or single container has no section and reads nothing.
func TestStatsNotForForeignContainers(t *testing.T) {
	b := statsBackend()
	m := newTestModel(t, i18n.English, b, ctWide, 40)
	send(m, "go:containers", "down", "enter")
	if len(statsCalls(b)) != 0 {
		t.Fatalf("calls = %+v", statsCalls(b))
	}
	if screen := m.render(); strings.Contains(screen, "Resource use") {
		t.Fatalf("section shown:\n%s", screen)
	}
}

// At 80 columns no line of the section is cut.
func TestStatsLinesAreNotCutAt80Columns(t *testing.T) {
	for lang, title := range map[i18n.Lang]string{i18n.English: "Resource use", i18n.German: "Auslastung"} {
		m := newTestModel(t, lang, statsBackend(), 80, 90)
		send(m, "enter")
		screen := m.render()
		_, rest, _ := strings.Cut(screen, title)
		panel, _, _ := strings.Cut(rest, "╰")
		if !strings.Contains(panel, "Whole stack") && !strings.Contains(panel, "Ganzer Stack") || strings.Contains(panel, "…") {
			t.Fatalf("the section is missing or a line is cut:\n%s", screen)
		}
	}
}

// markedRow reports whether the row of the list that the cursor marks holds the text.
func markedRow(screen, text string) bool {
	for _, l := range strings.Split(screen, "\n") {
		if strings.HasPrefix(l, ">") && strings.Contains(l, text) {
			return true
		}
	}
	return false
}
