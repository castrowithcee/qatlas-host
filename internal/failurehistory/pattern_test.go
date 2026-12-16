package failurehistory

import (
	"testing"
	"time"
)

func TestRecurringNeedsThreeDaysAtTheSameTimeOfDay(t *testing.T) {
	at := func(day, hour, minute int) time.Time { return time.Date(2030, 1, day, hour, minute, 0, 0, time.UTC) }
	for _, tt := range []struct {
		name  string
		times []time.Time
		want  bool
	}{
		{"three days", []time.Time{at(1, 3, 0), at(2, 3, 20), at(4, 2, 50)}, true},
		{"two days", []time.Time{at(1, 3, 0), at(2, 3, 0)}, false},
		{"one day three times", []time.Time{at(1, 3, 0), at(1, 3, 10), at(1, 3, 20)}, false},
		{"scattered", []time.Time{at(1, 3, 0), at(2, 9, 0), at(3, 15, 0), at(4, 21, 0)}, false},
		{"one just outside", []time.Time{at(1, 3, 0), at(2, 3, 0), at(3, 3, 31)}, false},
		{"at the edge", []time.Time{at(1, 2, 30), at(2, 3, 0), at(3, 3, 30)}, true},
		{"around midnight", []time.Time{at(1, 23, 50), at(3, 0, 5), at(4, 0, 10)}, true},
		{"among others", []time.Time{at(1, 3, 0), at(1, 12, 0), at(2, 3, 5), at(2, 18, 0), at(3, 3, 1)}, true},
		{"none", nil, false},
	} {
		if _, ok := Recurring(tt.times); ok != tt.want {
			t.Errorf("%s: %v", tt.name, ok)
		}
	}
	p := Pattern{Usual: at(1, 3, 0)}
	if !p.SameTime(at(5, 3, 29)) || p.SameTime(at(5, 14, 0)) {
		t.Error("the usual time of day is not told apart")
	}
}
