package notifier

import (
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

func TestHostSettingsUnknownFormatNumberIsRefusedAndKept(t *testing.T) {
	for name, doc := range formatnumtest.Cases("schema", hostSettingsSchema, `"channels":[]`) {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, HostSettingsFile)
			formatnumtest.Seed(t, path, doc)
			s, err := OpenHostSettings(dir)
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.List()
			formatnumtest.Refused(t, err, path)
			formatnumtest.Refused(t, s.Remove("ops"), path)
			formatnumtest.Unchanged(t, path, doc)
		})
	}
}

// The file of the host has its own number: a document of the instance format is not read as one of the host.
func TestHostSettingsAreWrittenInTheirOwnFormat(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenHostSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	c, err := Validate(Channel{Name: "ops", Type: TypeTelegram, ChatID: "-1001"}, &Secrets{Secret: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Add(c); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, HostSettingsFile))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Schema int `json:"schema"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || doc.Schema != hostSettingsSchema {
		t.Fatalf("schema = %d, %v", doc.Schema, err)
	}
	if _, err := os.Stat(filepath.Join(dir, settingsFile)); !os.IsNotExist(err) {
		t.Fatalf("the file of an instance was written: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, HostSettingsFile), []byte(`{"schema":5,"channels":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.List(); err == nil {
		t.Fatal("a document in the format of an instance was read")
	}
}
