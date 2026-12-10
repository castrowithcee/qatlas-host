package backuprun

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDumpsSummaryRoundTripsWithoutTextOfAContainer(t *testing.T) {
	p := filepath.Join(t.TempDir(), "dumps")
	at := time.Unix(1_700_000_000, 0).UTC()
	in := Dumps{Finished: at, Entries: []DumpEntry{
		{Engine: "system", Stack: "shop", Service: "db", Kind: "postgresql", State: DumpFailed},
		{Engine: "system", Stack: "blog", Kind: "copy", State: DumpSaved},
		{Engine: "rootless:alice", State: DumpUnreachable},
	}}
	if err := WriteDumps(p, in); err != nil {
		t.Fatal(err)
	}
	got, ok, err := ReadDumps(p)
	if err != nil || !ok || !got.Finished.Equal(at) || len(got.Entries) != 3 {
		t.Fatalf("%+v, %v, %v", got, ok, err)
	}
	if f := got.Failed(); len(f) != 2 || f[0].Stack != "shop" || f[1].Engine != "rootless:alice" {
		t.Fatalf("failed %+v", f)
	}
	if info, _ := os.Stat(p); info.Mode().Perm() != 0o640 {
		t.Errorf("mode %v", info.Mode())
	}
}

func TestDumpsSummaryOfAnotherFormatOrWithoutAFolderIsRefusedOrSkipped(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "dumps")
	if err := os.WriteFile(p, []byte(`{"format":9}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadDumps(p); err == nil || !strings.Contains(err.Error(), "format") {
		t.Fatalf("err = %v", err)
	}
	if _, ok, err := ReadDumps(filepath.Join(dir, "none")); ok || err != nil {
		t.Fatalf("%v, %v", ok, err)
	}
	if err := WriteDumps(filepath.Join(dir, "missing", "dumps"), Dumps{}); !os.IsNotExist(err) {
		t.Fatalf("err = %v", err)
	}
}
