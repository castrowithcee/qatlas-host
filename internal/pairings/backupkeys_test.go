package pairings

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

var keptNow = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)

type keptFixture struct {
	t   *testing.T
	dir string
	key keyescrow.Key
}

func newKeptFixture(t *testing.T) keptFixture {
	t.Helper()
	dir := t.TempDir()
	key, err := LoadOrCreateEscrowKey(Folder(dir))
	ok(t, err)
	return keptFixture{t, dir, key}
}

func (f keptFixture) seal(target, key string) string {
	f.t.Helper()
	s, err := keyescrow.Seal(f.key.Recipient(), target, key)
	ok(f.t, err)
	return s
}

func (f keptFixture) keep(host string, after time.Duration, sealed map[string]string) (map[string]time.Time, map[string]error) {
	f.t.Helper()
	kept, problems, err := KeepBackupKeys(Folder(f.dir), f.key, host, "SHA256:"+host, sealed, keptNow.Add(after))
	ok(f.t, err)
	return kept, problems
}

func (f keptFixture) count() int {
	f.t.Helper()
	keys, err := BackupKeys(Folder(f.dir))
	ok(f.t, err)
	return len(keys)
}

func TestABackupKeyIsKeptOnceAndAnOtherOneBesideIt(t *testing.T) {
	f := newKeptFixture(t)
	if kept, _ := f.keep("a", 0, map[string]string{"disk": f.seal("disk", "first-invented-key")}); !kept["disk"].Equal(keptNow) {
		t.Fatalf("kept = %v", kept)
	}
	if info, err := os.Stat(filepath.Join(f.dir, BackupKeysFile)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file: %v, %v", info, err)
	}
	before := readFile(t, f.dir, BackupKeysFile)
	if strings.Contains(before, "first-invented-key") {
		t.Fatal("the file holds the key")
	}
	// The same key encrypted anew changes nothing.
	if kept, _ := f.keep("a", time.Hour, map[string]string{"disk": f.seal("disk", "first-invented-key")}); !kept["disk"].Equal(keptNow) || readFile(t, f.dir, BackupKeysFile) != before {
		t.Fatalf("kept = %v", kept)
	}
	// A host without the target, or with none at all, takes nothing away.
	f.keep("a", time.Hour, nil)
	if kept, _ := f.keep("a", time.Hour, map[string]string{"disk": f.seal("disk", "second-invented-key")}); !kept["disk"].Equal(keptNow.Add(time.Hour)) || f.count() != 2 {
		t.Fatalf("kept = %v, %d keys", kept, f.count())
	}
	f.keep("b", 0, map[string]string{"disk": f.seal("disk", "first-invented-key")})
	if f.count() != 3 {
		t.Fatalf("%d keys", f.count())
	}
}

func TestAHostCannotPushOutOrFloodTheKeptKeys(t *testing.T) {
	f := newKeptFixture(t)
	for i := range maxKeysPerTarget {
		f.keep("a", 0, map[string]string{"disk": f.seal("disk", fmt.Sprintf("invented-key-%d", i))})
	}
	kept, problems := f.keep("a", 0, map[string]string{"disk": f.seal("disk", "one-too-many"), "nas": f.seal("nas", "invented-key")})
	if _, there := kept["disk"]; there || problems["disk"] == nil || kept["nas"].IsZero() || f.count() != maxKeysPerTarget+1 {
		t.Fatalf("kept %v, problems %v, %d keys", kept, problems, f.count())
	}
	if kept, _ := f.keep("a", time.Hour, map[string]string{"disk": f.seal("disk", "invented-key-0")}); !kept["disk"].Equal(keptNow) {
		t.Fatalf("the oldest key is gone: %v", kept)
	}
	many := map[string]string{}
	for i := range maxTargetsPerHost + 1 {
		name := fmt.Sprintf("t%02d", i)
		many[name] = f.seal(name, "invented-key")
	}
	if kept, problems := f.keep("b", 0, many); len(kept) != maxTargetsPerHost || len(problems) != 1 {
		t.Fatalf("kept %d, problems %v", len(kept), problems)
	}
}

func TestWhatThisInstanceCannotReadIsNotKept(t *testing.T) {
	f := newKeptFixture(t)
	other, err := keyescrow.NewKey()
	ok(t, err)
	foreign, err := keyescrow.Seal(other.Recipient(), "disk", "invented-key")
	ok(t, err)
	kept, problems := f.keep("a", 0, map[string]string{"disk": foreign, "nas": f.seal("other", "invented-key"), "x": "nonsense"})
	if len(kept) != 0 || len(problems) != 3 || f.count() != 0 {
		t.Fatalf("kept %v, problems %v", kept, problems)
	}
	if _, err := os.Stat(filepath.Join(f.dir, BackupKeysFile)); !os.IsNotExist(err) {
		t.Fatalf("a file was written: %v", err)
	}
}

func TestADamagedOrNewerFileOfTheKeptKeysIsRefusedAndKept(t *testing.T) {
	for name, c := range map[string]struct {
		content string
		format  bool
	}{
		"newer":     {`{"schema":2,"keys":[]}`, true},
		"no number": {`{"keys":[]}`, true},
		"damaged":   {`{"schema":1,"keys":[{"host":"a"}]}`, false},
		"more":      {`{"schema":1,"keys":[],"x":1}`, false},
	} {
		f := newKeptFixture(t)
		ok(t, os.WriteFile(filepath.Join(f.dir, BackupKeysFile), []byte(c.content), 0o600))
		_, _, err := KeepBackupKeys(Folder(f.dir), f.key, "a", "SHA256:a", map[string]string{"disk": f.seal("disk", "invented-key")}, keptNow)
		if err == nil || errors.Is(err, formatnum.ErrFormat) != c.format {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := BackupKeys(Folder(f.dir)); err == nil {
			t.Errorf("%s: it was read", name)
		}
		if errs := CheckFormat(f.dir); (len(errs) == 1) != c.format {
			t.Errorf("%s: CheckFormat = %v", name, errs)
		}
		if readFile(t, f.dir, BackupKeysFile) != c.content {
			t.Errorf("%s: the file changed", name)
		}
	}
}
