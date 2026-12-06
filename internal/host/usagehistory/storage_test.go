package usagehistory

import (
	"context"
	"errors"
	"testing"
	"time"
)

// fillExpired writes raw rows every 5 minutes for the days before base, most of them older than the retention.
func fillExpired(t *testing.T, s *Store, days int) {
	t.Helper()
	var batch []Measurement
	for i := range days * 288 {
		batch = append(batch, sample(time.Duration(i-days*288)*5*time.Minute, 1, uint64(i)))
	}
	write(t, s, batch...)
}

func TestCompactShrinksTheFileAfterDeletingExpiredRows(t *testing.T) {
	cfg := Config{Enabled: true, Raw: time.Hour, Minutes: 2 * time.Hour, Hours: 3 * time.Hour}
	s, _ := openTemp(t, cfg)
	fillExpired(t, s, 20)
	ctx := context.Background()
	oldest, ok, err := s.Oldest(ctx)
	if err != nil || !ok || !oldest.Equal(base.Add(-20*24*time.Hour)) {
		t.Fatalf("oldest = %v %v %v", oldest, ok, err)
	}
	before, err := s.Size()
	if err != nil || before == 0 {
		t.Fatalf("size %d, %v", before, err)
	}
	freed, err := s.Compact(ctx, base, func(string) (uint64, error) { return 1 << 40, nil })
	if err != nil {
		t.Fatal(err)
	}
	after, _ := s.Size()
	if freed <= 0 || after >= before || freed != before-after {
		t.Fatalf("before %d after %d freed %d", before, after, freed)
	}
	if oldest, _, _ := s.Oldest(ctx); oldest.Before(base.Add(-3 * time.Hour)) {
		t.Fatalf("a row older than the longest retention is left: %v", oldest)
	}
	if n := count(t, s, "raw"); n == 0 || n > 13 {
		t.Fatalf("%d raw rows left, want the last hour only", n)
	}
}

func TestCompactWithTooLittleSpaceStillDeletesExpiredRows(t *testing.T) {
	cfg := Config{Enabled: true, Raw: time.Hour, Minutes: 2 * time.Hour, Hours: 3 * time.Hour}
	s, _ := openTemp(t, cfg)
	fillExpired(t, s, 2)
	var asked string
	_, err := s.Compact(context.Background(), base, func(dir string) (uint64, error) { asked = dir; return 10, nil })
	if !errors.Is(err, ErrNoSpace) {
		t.Fatalf("err = %v, want ErrNoSpace", err)
	}
	if asked == "" {
		t.Fatal("the free space of the folder was not checked")
	}
	if n := count(t, s, "raw"); n > 13 {
		t.Fatalf("%d raw rows left, want the last hour only", n)
	}
}

func TestOldestOfAnEmptyDatabaseIsMissing(t *testing.T) {
	s, _ := openTemp(t, DefaultConfig())
	if _, ok, err := s.Oldest(context.Background()); ok || err != nil {
		t.Fatalf("ok %v err %v", ok, err)
	}
}
