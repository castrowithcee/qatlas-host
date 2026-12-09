package usagehistory

import (
	"context"
	"io/fs"
	"path/filepath"
	"strconv"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-kit/sqlite"
)

func inodeSample(at time.Duration, used, total uint64) Measurement {
	m := sample(at, 10, 100)
	m.Filesystems[0].InodesUsed, m.Filesystems[0].InodesTotal = used, total
	return m
}

// schema1File creates a history file as version 1 wrote it, with one raw value.
func schema1File(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "metrics.db")
	first, err := fs.ReadFile(migrationFiles, "migrations/0001_usage_history.sql")
	if err != nil {
		t.Fatal(err)
	}
	kit, err := sqlite.Open(path, sqlite.Options{
		Migrations: fstest.MapFS{"0001_usage_history.sql": {Data: first}}, Label: "usage history"})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"INSERT INTO raw (ts, cpu_percent) VALUES (" + strconv.FormatInt(base.Unix(), 10) + ", 42)",
		"INSERT INTO raw_fs (ts, mount, used, total) VALUES (" + strconv.FormatInt(base.Unix(), 10) + ", '/data', 700, 5000)",
	} {
		if _, err := kit.SQL().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := kit.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSchema1FileMigratesAndKeepsOldValues(t *testing.T) {
	path := schema1File(t)
	s, err := Open(path, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	now := base.Add(time.Hour)
	res, err := s.Read(context.Background(), now, Query{From: base.Add(-time.Minute), To: now, Resolution: ResolutionRaw})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Point{}
	for _, se := range res.Series {
		if len(se.Points) == 1 {
			got[se.Metric+se.Mount] = se.Points[0]
		}
	}
	if got["cpu_percent"].Mean != 42 || got[MetricFilesystem+"/data"].Mean != 700 {
		t.Fatalf("old values not readable: %+v", got)
	}
	var used, total any = 1, 1
	if err := s.db.QueryRow("SELECT inodes_used, inodes_total FROM raw_fs").Scan(&used, &total); err != nil || used != nil || total != nil {
		t.Fatalf("old row must have NULL inodes: %v %v %v", used, total, err)
	}
}

func TestInodesAreStoredAndAggregated(t *testing.T) {
	s, _ := openTemp(t, DefaultConfig())
	m := time.Minute
	write(t, s, inodeSample(0, 10, 100), inodeSample(10*time.Second, 30, 100), sample(20*time.Second, 10, 100),
		inodeSample(m, 50, 100), inodeSample(2*m, 70, 200), inodeSample(time.Hour, 1, 1))
	var avg float64
	var maxUsed, total int64
	if err := s.db.QueryRow("SELECT inodes_used_avg, inodes_used_max, inodes_total FROM minute_fs WHERE ts = ?", base.Unix()).Scan(&avg, &maxUsed, &total); err != nil {
		t.Fatal(err)
	}
	if avg != 20 || maxUsed != 30 || total != 100 {
		t.Fatalf("minute: avg %v max %v total %v, want 20, 30 and 100 (a value without inodes is skipped)", avg, maxUsed, total)
	}
	if err := s.db.QueryRow("SELECT inodes_used_avg, inodes_used_max, inodes_total FROM hour_fs WHERE ts = ?", base.Unix()).Scan(&avg, &maxUsed, &total); err != nil {
		t.Fatal(err)
	}
	if avg != (20.0+50+70)/3 || maxUsed != 70 || total != 200 {
		t.Fatalf("hour: avg %v max %v total %v", avg, maxUsed, total)
	}
}

func TestFilesystemWithoutInodesStoresNull(t *testing.T) {
	s, _ := openTemp(t, DefaultConfig())
	write(t, s, sample(0, 10, 100), sample(time.Minute, 10, 100), sample(2*time.Minute, 10, 100))
	var used, total any = 1, 1
	if err := s.db.QueryRow("SELECT inodes_used, inodes_total FROM raw_fs LIMIT 1").Scan(&used, &total); err != nil || used != nil || total != nil {
		t.Fatalf("want NULL: %v %v %v", used, total, err)
	}
	var avg any = 1
	if err := s.db.QueryRow("SELECT inodes_used_avg FROM minute_fs LIMIT 1").Scan(&avg); err != nil || avg != nil {
		t.Fatalf("want NULL: %v %v", avg, err)
	}
}
