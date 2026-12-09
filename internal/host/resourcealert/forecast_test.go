package resourcealert

import (
	"testing"
	"time"
)

const gb = 1 << 30

var fnow = time.Date(2030, 3, 1, 0, 0, 0, 0, time.UTC)

// series makes hourly points ending at fnow, the value of hour i (0 oldest) given by f.
func series(hours int, f func(i int) float64) []Point {
	var pts []Point
	for i := 0; i < hours; i++ {
		pts = append(pts, Point{Time: fnow.Add(-time.Duration(hours-i) * time.Hour), UsedBytes: f(i) * gb})
	}
	return pts
}

func growth(perHour float64) func(int) float64 {
	return func(i int) float64 { return 100 + perHour*float64(i) }
}

func TestPredict(t *testing.T) {
	cases := []struct {
		name   string
		pts    []Point
		total  uint64
		ok     bool
		lo, hi float64 // days
	}{
		// 72 hours at 1 GB/h end at 171 GB of 500 GB: 329 hours left, about 13.7 days
		{"steady growth", series(72, growth(1)), 500 * gb, true, 13, 14.5},
		// 2 GB/h: 244 GB now, 256 left, about 5.3 days
		{"fast growth", series(72, growth(2)), 500 * gb, true, 5, 5.6},
		{"flat", series(72, func(int) float64 { return 100 }), 500 * gb, true, maxForecastDays, maxForecastDays},
		{"falling", series(72, growth(-1)), 500 * gb, true, maxForecastDays, maxForecastDays},
		{"too few points", series(47, growth(1)), 500 * gb, false, 0, 0},
		{"no size", series(72, growth(1)), 0, false, 0, 0},
		{"full already", series(72, growth(1)), 150 * gb, true, 0, 0},
		{"spike at the end", series(72, func(i int) float64 {
			if i >= 66 {
				return 400
			}
			return 100
		}), 500 * gb, true, maxForecastDays, maxForecastDays},
		{"spike in the middle", series(72, func(i int) float64 {
			if i >= 30 && i < 36 {
				return 400
			}
			return 100
		}), 500 * gb, true, maxForecastDays, maxForecastDays},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, ok := Predict(c.pts, c.total, fnow)
			if ok != c.ok || d < c.lo || d > c.hi {
				t.Fatalf("got %v, %v; want %v in [%v, %v]", d, ok, c.ok, c.lo, c.hi)
			}
		})
	}
}

func TestPredictSpanTooShort(t *testing.T) {
	// 50 points in 25 hours, half-hour steps
	var pts []Point
	for i := 0; i < 50; i++ {
		pts = append(pts, Point{Time: fnow.Add(-time.Duration(50-i) * 30 * time.Minute), UsedBytes: float64(i) * gb})
	}
	if _, ok := Predict(pts, 500*gb, fnow); ok {
		t.Fatal("short span accepted")
	}
}

func TestPredictIgnoresOldPoints(t *testing.T) {
	// growth 40 days ago, flat for the last 3 days
	old := series(24*40, growth(1))
	flat := series(72, func(int) float64 { return 100 })
	if d, ok := Predict(append(old[:24*30], flat...), 500*gb, fnow); !ok || d != maxForecastDays {
		t.Fatalf("got %v, %v", d, ok)
	}
}

func hist(pts []Point) []History {
	return []History{{Mount: "/data", TotalBytes: 500 * gb, Points: pts}}
}

func TestForecastWarnsAndResolves(t *testing.T) {
	e := newEval(t)
	// 13.7 days left: no warning with a horizon of 7
	if got := e.EvaluateForecast(fnow, hist(series(72, growth(1)))); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	// 2 GB/h: about 5.3 days
	got := e.EvaluateForecast(fnow, hist(series(72, growth(2))))
	if len(got) != 1 || got[0].Kind != KindForecast || got[0].To != LevelWarning || got[0].Threshold != 7 || got[0].Value >= 7 || got[0].Time != fnow {
		t.Fatalf("got %+v", got)
	}
	if a := e.Active(); len(a) != 1 || a[0].Kind != KindForecast {
		t.Fatalf("active %+v", a)
	}
	// still warning: no second transition
	if got := e.EvaluateForecast(fnow.Add(time.Hour), hist(series(72, growth(2)))); len(got) != 0 {
		t.Fatalf("repeated: %v", got)
	}
}

func TestForecastHysteresis(t *testing.T) {
	e := newEval(t)
	e.EvaluateForecast(fnow, hist(series(72, growth(2))))
	// slows to 1.6 GB/h, 7.4 days: above the horizon but inside the margin (up to 8.05), the warning stays
	if got := e.EvaluateForecast(fnow, hist(series(72, growth(1.6)))); len(got) != 0 {
		t.Fatalf("margin: %v", got)
	}
	// 1.5 GB/h, 8.1 days: clears
	got := e.EvaluateForecast(fnow, hist(series(72, growth(1.5))))
	if len(got) != 1 || got[0].From != LevelWarning || got[0].To != LevelOK || got[0].Threshold != 7 {
		t.Fatalf("got %+v", got)
	}
	if len(e.Active()) != 0 {
		t.Fatal("still active")
	}
}

func TestForecastTooLittleDataKeepsState(t *testing.T) {
	e := newEval(t)
	e.EvaluateForecast(fnow, hist(series(72, growth(2))))
	if got := e.EvaluateForecast(fnow, hist(series(10, growth(2)))); len(got) != 0 || len(e.Active()) != 1 {
		t.Fatalf("got %v", got)
	}
}

func TestForecastSpikeDoesNotWarn(t *testing.T) {
	e := newEval(t)
	pts := series(72, func(i int) float64 {
		if i >= 66 {
			return 450
		}
		return 100
	})
	if got := e.EvaluateForecast(fnow, hist(pts)); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestForecastVanishedFilesystemResolves(t *testing.T) {
	e := newEval(t)
	e.EvaluateForecast(fnow, hist(series(72, growth(2))))
	if got := e.EvaluateForecast(fnow, nil); len(got) != 1 || !got[0].Gone || got[0].To != LevelOK {
		t.Fatalf("got %v", got)
	}
}

func TestForecastSuppressedAtCritical(t *testing.T) {
	e := newEval(t)
	e.EvaluateForecast(fnow, hist(series(72, growth(2))))
	run(e, 0, rep(97, 6), disk) // /data is critical
	got := e.EvaluateForecast(fnow, hist(series(72, growth(2))))
	if len(got) != 1 || got[0].To != LevelOK {
		t.Fatalf("running warning not ended: %v", got)
	}
	if got := e.EvaluateForecast(fnow, hist(series(72, growth(2)))); len(got) != 0 {
		t.Fatalf("warned at critical: %v", got)
	}
}

func TestForecastDisabled(t *testing.T) {
	e := newEval(t)
	e.EvaluateForecast(fnow, hist(series(72, growth(2))))
	s := testSettings()
	s.Forecast.Enabled = false
	_ = e.SetSettings(s)
	if got := e.EvaluateForecast(fnow, hist(series(72, growth(2)))); len(got) != 1 || got[0].To != LevelOK {
		t.Fatalf("got %v", got)
	}
}
