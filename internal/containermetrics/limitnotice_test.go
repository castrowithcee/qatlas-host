package containermetrics

import (
	"context"
	"testing"
	"time"
)

func nearList(stack, container string, limit float64, res ...Resource) []ContainerLimits {
	c := ContainerLimits{Stack: stack, Container: container}
	for _, r := range res {
		c.Near = append(c.Near, Near{Resource: r, Limit: limit})
	}
	return []ContainerLimits{c}
}

func unnoticed(t *testing.T, s *Store, at time.Time, list []ContainerLimits) int {
	t.Helper()
	got, err := s.Unnoticed(context.Background(), at, list)
	if err != nil {
		t.Fatal(err)
	}
	return len(got)
}

func TestAWarningComesOnceWhileTheSituationLastsAndAgainAfterIt(t *testing.T) {
	s, _, _ := open(t)
	near := nearList("shop", "shop-web-1", 1000, Memory, Processes)
	if n := unnoticed(t, s, t0, near); n != 2 {
		t.Fatalf("first = %d", n)
	}
	if n := unnoticed(t, s, t0.Add(5*time.Minute), near); n != 0 {
		t.Fatalf("while it lasts = %d", n)
	}
	// The memory is fine again, the processes stay near.
	if n := unnoticed(t, s, t0.Add(10*time.Minute), nearList("shop", "shop-web-1", 1000, Processes)); n != 0 {
		t.Fatalf("one ended = %d", n)
	}
	if n := unnoticed(t, s, t0.Add(15*time.Minute), near); n != 1 {
		t.Fatalf("memory again = %d", n)
	}
}

func TestAChangedLimitIsANewWarningAndAGoneContainerIsForgotten(t *testing.T) {
	s, _, _ := open(t)
	unnoticed(t, s, t0, nearList("shop", "shop-web-1", 1000, Memory))
	if n := unnoticed(t, s, t0, nearList("shop", "shop-web-1", 2000, Memory)); n != 1 {
		t.Fatalf("new limit = %d", n)
	}
	unnoticed(t, s, t0, nil)
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM limit_notices").Scan(&n); err != nil || n != 0 {
		t.Fatalf("records = %d, %v", n, err)
	}
}

func TestForgetDeletesTheWarningsOfAStack(t *testing.T) {
	s, _, _ := open(t)
	unnoticed(t, s, t0, nearList("shop", "shop-web-1", 1000, Memory))
	if err := s.Forget(context.Background(), "shop"); err != nil {
		t.Fatal(err)
	}
	if n := unnoticed(t, s, t0, nearList("shop", "shop-web-1", 1000, Memory)); n != 1 {
		t.Fatalf("after forget = %d", n)
	}
}

func TestWriteTellsWhenTheLimitRefusedAProcess(t *testing.T) {
	s, _, _ := open(t)
	write(t, s, t0, sample("id1", stats(0, 0, 0)))
	refused, err := s.Write(context.Background(), t0.Add(time.Minute), []Sample{sample("id1", stats(0, 0, 0))})
	if err != nil || refused {
		t.Fatalf("refused = %v, %v", refused, err)
	}
	refused, err = s.Write(context.Background(), t0.Add(2*time.Minute), []Sample{sample("id1", stats(0, 3, 0))})
	if err != nil || !refused {
		t.Fatalf("refused = %v, %v", refused, err)
	}
}
