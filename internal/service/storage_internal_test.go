package service

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The action log removes its own expired day files when it appends, so a service never shows one for long;
// the measurement is tested on files alone.
func TestAuditUsageCountsTheDayFilesBeyondTheRetentionAsExpired(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{"2030-01-01.jsonl": "{}\n", "2030-03-30.jsonl": "{}\n{}\n", "notes.txt": "x"} {
		if err := os.MkdirAll(filepath.Join(dir, "audit"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "audit", name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := &storageService{stateDir: dir, now: func() time.Time { return time.Date(2030, 4, 2, 12, 0, 0, 0, time.UTC) }}
	info, expired, err := s.auditUsage()
	if err != nil {
		t.Fatal(err)
	}
	if info.SizeBytes != 9 || expired != 3 || info.Oldest == nil || info.Oldest.Format(time.DateOnly) != "2030-01-01" {
		t.Errorf("info = %+v, expired = %d", info, expired)
	}
}
