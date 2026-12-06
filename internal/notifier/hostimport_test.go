package notifier

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

func TestHostImportRoundTripsPrivatelyAndIsRemoved(t *testing.T) {
	dir := t.TempDir()
	if _, err := ReadHostImport(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("without a file = %v", err)
	}
	c, err := Validate(Channel{Name: "ops", Type: TypeTelegram, ChatID: "-1001"}, &Secrets{Secret: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	token := rand.Text()
	if err := WriteHostImport(dir, HostImport{Channels: []Channel{c}, Credentials: map[string]string{SecretName("ops"): token}}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(filepath.Join(dir, HostImportFile))
	if err != nil || info.Mode().Perm() != 0o600 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		t.Fatalf("file = %v, %v", info, err)
	}
	got, err := ReadHostImport(dir)
	if err != nil || len(got.Channels) != 1 || got.Channels[0].Name != "ops" || got.Credentials[SecretName("ops")] != token {
		t.Fatalf("read = %+v, %v", got.Channels, err)
	}
	if err := RemoveHostImport(dir); err != nil {
		t.Fatal(err)
	}
	if err := RemoveHostImport(dir); err != nil {
		t.Fatalf("a second removal = %v", err)
	}
	if names, _ := os.ReadDir(dir); len(names) != 0 {
		t.Fatalf("left = %v", names)
	}
}

func TestHostImportRefusesACredentialOfNoChannel(t *testing.T) {
	err := WriteHostImport(t.TempDir(), HostImport{Credentials: map[string]string{SecretName("ops"): rand.Text()}})
	if err == nil {
		t.Fatal("a credential of no channel was written")
	}
}

func TestHostImportUnknownFormatNumberIsRefusedAndKept(t *testing.T) {
	for name, doc := range formatnumtest.Cases("schema", hostImportSchema, `"channels":[],"credentials":{}`) {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, HostImportFile)
			formatnumtest.Seed(t, path, doc)
			_, err := ReadHostImport(dir)
			formatnumtest.Refused(t, err, path)
			formatnumtest.Unchanged(t, path, doc)
		})
	}
}

func TestImportStoresChannelsOnlyIntoAnEmptyFile(t *testing.T) {
	s, err := OpenHostSettings(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a, _ := Validate(Channel{Name: "ops", Type: TypeTelegram, ChatID: "-1001"}, &Secrets{Secret: rand.Text()})
	b, _ := Validate(Channel{Name: "alerts", Type: TypeTelegram, ChatID: "-1002"}, &Secrets{Secret: rand.Text()})
	if err := s.Import([]Channel{a, b}); err != nil {
		t.Fatal(err)
	}
	if list, err := s.List(); err != nil || len(list) != 2 || list[0].Name != "alerts" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if err := s.Import([]Channel{a}); !errors.Is(err, ErrExists) {
		t.Fatalf("a second import = %v", err)
	}
}
