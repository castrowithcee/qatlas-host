package changelog

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// seedList stores a release list read at fetched, as an earlier answer would have.
func seedList(c *Client, fetched time.Time) {
	c.writeCache(testSource.Repo, cacheFile{Version: cacheVersion, Repo: "example-org/example-app", FetchedAt: fetched,
		Releases: []Release{{Version: "1.1.0", Tag: "v1.1.0", Body: "notes"}}})
}

func TestStoredOnlyServesOldListWithAge(t *testing.T) {
	f := newFake(t, standardReleases())
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	seedList(f.client(Options{CacheDir: dir, Now: func() time.Time { return now }}), now.Add(-10*24*time.Hour))

	c := f.client(Options{CacheDir: dir, StoredOnly: true, Now: func() time.Time { return now }})
	res := c.Changelogs(context.Background(), testSource, "1.0.0", "1.1.0")
	if res.Reason != "" || len(res.Releases) != 1 || !res.Stale || res.Asked || !res.FetchedAt.Equal(now.Add(-10*24*time.Hour)) {
		t.Fatalf("%+v", res)
	}
	if f.requests.Load() != 0 {
		t.Fatalf("%d requests", f.requests.Load())
	}
}

func TestStoredOnlyWithoutListAsksNothing(t *testing.T) {
	f := newFake(t, standardReleases())
	c := f.client(Options{CacheDir: t.TempDir(), StoredOnly: true})
	res := c.Changelogs(context.Background(), testSource, "1.2.3", "1.4.0")
	if res.Reason != ReasonNotAllowedYet || res.Asked || f.requests.Load() != 0 {
		t.Fatalf("%+v, %d requests", res, f.requests.Load())
	}
}

func TestOldListIsFetchedAgainWhenAllowed(t *testing.T) {
	f := newFake(t, standardReleases())
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	c := f.client(Options{CacheDir: dir, Now: func() time.Time { return now }})
	seedList(c, now.Add(-30*time.Hour))
	res := c.Changelogs(context.Background(), testSource, "1.2.3", "1.4.0")
	if res.Reason != "" || !res.Asked || res.Stale || !res.FetchedAt.Equal(now) {
		t.Fatalf("%+v", res)
	}
}

func TestVersion2CacheCountsAsEmptyAndIsReplaced(t *testing.T) {
	f := newFake(t, standardReleases())
	dir := filepath.Join(t.TempDir(), "cache")
	now := time.Now()
	c := f.client(Options{CacheDir: dir, StoredOnly: true, Now: func() time.Time { return now }})
	path := c.cachePath(testSource.Repo)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := `{"version":2,"repo":"example-org/example-app","fetched_at":"` + now.Format(time.RFC3339) +
		`","releases":[{"version":"1.1.0","tag":"v1.1.0"}]}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if res := c.Changelogs(context.Background(), testSource, "1.0.0", "1.1.0"); res.Reason != ReasonNotAllowedYet {
		t.Fatalf("version 2 was read: %+v", res)
	}
	fetching := f.client(Options{CacheDir: dir, Now: func() time.Time { return now }})
	if res := fetching.Changelogs(context.Background(), testSource, "1.2.3", "1.4.0"); res.Reason != "" || !res.Asked {
		t.Fatalf("%+v", res)
	}
	if cf, ok := fetching.readCache(testSource.Repo); !ok || cf.Version != 3 {
		t.Fatalf("version 2 file not replaced: %+v %v", cf, ok)
	}
}

func TestCleanCacheKeepsThirtyDays(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	write := func(name string, age time.Duration) {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(`{"version":3}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	write("day2_repo.json", 48*time.Hour)
	write("day29_repo.json", 29*24*time.Hour)
	write("day31_repo.json", 31*24*time.Hour)
	if n := CleanCache(dir, CacheRetention, now); n != 1 {
		t.Fatalf("removed %d", n)
	}
	if _, err := os.Stat(filepath.Join(dir, "day31_repo.json")); !os.IsNotExist(err) {
		t.Fatal("a list older than 30 days stays")
	}
}
