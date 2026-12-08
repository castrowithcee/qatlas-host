package tui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// cpuRow is the CPU row of the tests, 100 at the top of its line.
func cpuRow(pct float64) usageRow {
	return usageRow{label: "CPU", frac: pct / 100, text: "42 %", key: "cpu", hi: 100}
}

func feed(m *Model, n int, v float64) {
	for range n {
		r := sample()
		r.CPUPercent = &v
		m.ov.usage.lines.record(r)
	}
}

// afterText is the part of a row after its value, where the line stands.
func afterText(row string) string { return row[strings.Index(row, "42 %")+4:] }

func TestTheLineHoldsOnePointPerMeasurementAndTheLastOnesOnly(t *testing.T) {
	for _, tc := range []struct {
		name    string
		charset kittui.CharsetMode
		perCell int // measurements a cell draws
	}{{"unicode", kittui.CharsetUnicode, 2}, {"ascii", kittui.CharsetASCII, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestModelIn(t, i18n.English, demoBackend(), wideWidth, goldenRows, tc.charset)
			m.ov.usage.lines = lineState{}
			// 2+3+2+4+2 = 13 cells come before the line, text width 4, label 3.
			const before = 13
			blank := afterText(m.usageRows([]usageRow{cpuRow(42)}, 120)[0])
			if strings.Trim(blank, " ") != "" {
				t.Fatalf("a line without measurements draws %q", blank)
			}
			high := m.styles.SparklineWith([]float64{100, 100}[:tc.perCell], 0, 100, 1, lineOptions)
			for n := 1; n <= 5; n++ {
				feed(m, 1, 100)
				got := strings.ReplaceAll(afterText(m.usageRows([]usageRow{cpuRow(42)}, 120)[0]), " ", "")
				if want := (n + tc.perCell - 1) / tc.perCell; utf8.RuneCountInString(got) != want {
					t.Fatalf("%d measurements: %q", n, got)
				}
			}
			// More measurements than the line holds: the oldest fall out of the buffer and of the line.
			feed(m, 2*lineMaxCells, 0)
			if n := len(m.ov.usage.lines["cpu"]); n != lineKeep {
				t.Fatalf("buffer holds %d", n)
			}
			if got := afterText(m.usageRows([]usageRow{cpuRow(42)}, 120)[0]); strings.Contains(got, high) {
				t.Fatalf("an old measurement is still drawn: %q", got)
			}
			// Narrower, the line shows the last measurements only.
			feed(m, 4, 100)
			narrow := afterText(m.usageRows([]usageRow{cpuRow(42)}, before+10)[0])
			if strings.Count(narrow, high) != 4/tc.perCell {
				t.Fatalf("narrow: %q", narrow)
			}
			// Too little room for a line leaves label and value.
			if got := m.usageRows([]usageRow{cpuRow(42)}, before+lineMinCells-1)[0]; strings.TrimRight(afterText(got), " ") != "" {
				t.Fatalf("a line below the minimum width: %q", got)
			}
		})
	}
}

func TestNoRowShowsABarAndTheValueCarriesTheWarning(t *testing.T) {
	m := newTestModelIn(t, i18n.English, demoBackend(), wideWidth, goldenRows, kittui.CharsetUnicode)
	m.profile = kittui.ProfileTrueColor
	m.restyle()
	plain := cpuRow(10)
	if got := m.usageText(plain); got != "42 %" {
		t.Fatalf("a normal value is styled: %q", got)
	}
	warn, fail := m.usageText(cpuRow(usageWarnAt)), m.usageText(cpuRow(usageFailAt))
	if warn == "42 %" || fail == "42 %" || warn == fail || !strings.Contains(warn, "42 %") {
		t.Fatalf("warn %q, fail %q", warn, fail)
	}
	m.profile = kittui.ProfileNone
	m.restyle()
	r := sample()
	m.ov.usage.cur = &r
	if screen := m.render(); strings.ContainsAny(screen, "█▓▒░") {
		t.Fatalf("a bar is drawn:\n%s", screen)
	}
}

func TestTheOverviewReadsNoHistoryAndTheLineFillsFromTheStream(t *testing.T) {
	f := newFakeUsage()
	m, sent := ovUsageModel(t, f)
	send(m, "go:overview")
	waitFor(t, f.started, "the stream to open")
	for i := range 3 {
		r := sample()
		r.CPUPercent = cpu(float64(10 * (i + 1)))
		f.emit <- r
		take(t, m, sent)
	}
	if got := m.ov.usage.lines["cpu"]; len(got) != 3 || got[0] != 10 || got[2] != 30 {
		t.Fatalf("points %v", got)
	}
	// A new visit starts with an empty line.
	send(m, "go:stacks")
	waitFor(t, f.stopped, "the stream to close")
	send(m, "go:overview")
	waitFor(t, f.started, "the stream to open again")
	if len(m.ov.usage.lines) != 0 {
		t.Fatalf("points of the last visit: %v", m.ov.usage.lines)
	}
}

// goldenLines draws the overview with a line of fixed measurements per value.
func goldenLines(t *testing.T, name string, charset kittui.CharsetMode) {
	t.Helper()
	for size, width := range goldenSizes {
		t.Run(size, func(t *testing.T) {
			m := newTestModelIn(t, i18n.English, demoBackend(), width, goldenRows, charset)
			send(m, "go:overview")
			m.ov.usage.shown = true
			s := sample()
			m.ov.usage.cur, m.ov.usage.lines = &s, lineState{}
			for i := range 60 {
				r := sample()
				r.CPUPercent = cpu(float64(i) * 100 / 59)
				r.Load.One = float64(i%8) / 2
				r.Memory.UsedBytes = 2<<30 + uint64(i)<<24
				r.Filesystems[0].UsedBytes = 80<<30 + uint64(i)<<28
				m.ov.usage.lines.record(r)
			}
			screen := m.render()
			checkScreen(t, screen, width, goldenRows)
			checkGolden(t, name+"."+size+".golden", screen+"\n")
		})
	}
}

func TestGoldenOverviewUsageLine(t *testing.T) {
	goldenLines(t, "overview.usage.line.en", kittui.CharsetUnicode)
}

func TestGoldenOverviewUsageLineASCII(t *testing.T) {
	goldenLines(t, "overview.usage.line.en.ascii", kittui.CharsetASCII)
}
