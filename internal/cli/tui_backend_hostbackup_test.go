package cli

import (
	"context"
	"os"
	"testing"
)

func TestTUIBackendHostBackupReadsAndWritesTheSwitchFile(t *testing.T) {
	file := useHostBackup(t, 0)
	b := &engineBackend{}
	ctx := context.Background()
	if got, err := b.HostBackup(ctx); err != nil || got.Off || got.Problem != "" || got.File != file {
		t.Fatalf("missing file: %+v, %v", got, err)
	}
	if got, err := b.HostBackupSet(ctx, false); err != nil || !got.Off {
		t.Fatalf("switch off: %+v, %v", got, err)
	}
	if got, err := b.HostBackup(ctx); err != nil || !got.Off {
		t.Fatalf("read after off: %+v, %v", got, err)
	}
	if got, err := b.HostBackupSet(ctx, true); err != nil || got.Off {
		t.Fatalf("switch on: %+v, %v", got, err)
	}
}

func TestTUIBackendHostBackupKeepsAnUnusableFile(t *testing.T) {
	file := useHostBackup(t, 0)
	if err := os.MkdirAll(file[:len(file)-len("/backup.json")], 0o755); err != nil {
		t.Fatal(err)
	}
	const damaged = "{not json"
	if err := os.WriteFile(file, []byte(damaged), 0o644); err != nil {
		t.Fatal(err)
	}
	b := &engineBackend{}
	if got, err := b.HostBackup(context.Background()); err != nil || got.Problem == "" || got.Off {
		t.Fatalf("read: %+v, %v", got, err)
	}
	if _, err := b.HostBackupSet(context.Background(), false); err == nil {
		t.Fatal("the unusable file was overwritten")
	}
	if data, _ := os.ReadFile(file); string(data) != damaged {
		t.Fatalf("file changed: %q", data)
	}
}
