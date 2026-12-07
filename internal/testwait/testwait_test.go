package testwait

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	for in, want := range map[string]float64{"": 1, "1": 1, "2.5": 2.5, "10": 10} {
		if got := parse(in); got != want {
			t.Errorf("parse(%q) = %v, want %v", in, got, want)
		}
	}
	for _, in := range []string{"x", "0", "0.5", "-2", "NaN", "Inf"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("parse(%q) did not panic", in)
				}
			}()
			parse(in)
		}()
	}
}

func TestScaleAndDeadlineUseTheFactor(t *testing.T) {
	f := factor()
	if got, want := Scale(time.Second), time.Duration(float64(time.Second)*f); got != want {
		t.Fatalf("Scale = %v, want %v", got, want)
	}
	before := time.Now()
	if d := Deadline(time.Second); d.Before(before.Add(Scale(time.Second))) || d.After(time.Now().Add(Scale(time.Second))) {
		t.Fatalf("Deadline = %v, want %v from now", d, Scale(time.Second))
	}
}

func TestUntilReturnsOnceTheConditionHolds(t *testing.T) {
	n := 0
	Until(t, time.Second, "the third call", func() bool { n++; return n == 3 })
	if n != 3 {
		t.Fatalf("cond called %d times, want 3", n)
	}
}
