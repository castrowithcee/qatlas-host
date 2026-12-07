// Package testwait gives tests one way to wait on a condition with a real-time limit. The limit scales with
// the environment variable TEST_WAIT_SCALE, so a loaded CI machine gets more time than a developer machine.
package testwait

import (
	"math"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"
)

// Env names the variable holding the factor. Unset or empty means 1.
const Env = "TEST_WAIT_SCALE"

var factor = sync.OnceValue(func() float64 { return parse(os.Getenv(Env)) })

// parse panics on a value that is not a finite number of at least 1: a typo must not silently shorten limits.
func parse(s string) float64 {
	if s == "" {
		return 1
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 1 {
		panic(Env + " must be a number of at least 1, got " + strconv.Quote(s))
	}
	return f
}

// Scale returns d multiplied by the factor.
func Scale(d time.Duration) time.Duration {
	return time.Duration(float64(d) * factor())
}

// Deadline returns the moment Scale(d) from now, for APIs that take a point in time.
func Deadline(d time.Duration) time.Time {
	return time.Now().Add(Scale(d))
}

// Until polls cond until it holds and fails the test after Scale(limit).
func Until(t testing.TB, limit time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := Deadline(limit)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}
