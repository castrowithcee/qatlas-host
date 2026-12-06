package hostservice

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func asRoot(net.Conn) (uint32, error) { return 0, nil }

// handedOver is a webhook channel with its credentials, made up for this test run, as the update hands it over.
func handedOver(t *testing.T, name string) (notifier.HostImport, []string) {
	t.Helper()
	url, key := inventedURL("https"), rand.Text()
	c, err := notifier.Validate(notifier.Channel{Name: name, Type: notifier.TypeWebhook}, &notifier.Secrets{Secret: url, Key: key})
	if err != nil {
		t.Fatal(err)
	}
	return notifier.HostImport{Channels: []notifier.Channel{c},
		Credentials: map[string]string{notifier.SecretName(name): url, notifier.KeyName(name): key}}, []string{url, key}
}

func seedImport(t *testing.T, stateDir string, imp notifier.HostImport) {
	t.Helper()
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := notifier.WriteHostImport(stateDir, imp); err != nil {
		t.Fatal(err)
	}
}

func TestTheHostTakesHandedOverChannelsAtItsStartAndRemovesTheFile(t *testing.T) {
	imp, secrets := handedOver(t, "ops")
	sender := &fakeSender{}
	e := startCfg(t, asRoot, func(stateDir string, c *Config) {
		seedImport(t, stateDir, imp)
		c.notifySender = sender
	})
	var list control.NotifyListResult
	if err := e.do(control.NotifyListCommand, nil, &list); err != nil || len(list.Channels) != 1 || list.Channels[0].Name != "ops" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if err := e.do(control.NotifyTestCommand, control.NotifyNameArgs{Name: "ops"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := sender.messages(); len(got) != 1 {
		t.Fatalf("sent = %+v", got)
	} else if w, _ := got[0].ch.(kitnotify.Webhook); w.URL != secrets[0] || w.Key != secrets[1] {
		t.Fatal("the test message did not use the handed over credentials")
	}
	if names := dirNames(t, filepath.Join(e.stateDir, credentials.ValuesDir)); !slices.Equal(names, []string{"notify.ops", "notify.ops.key"}) {
		t.Fatalf("credentials = %v", names)
	}
	if _, err := os.Lstat(filepath.Join(e.stateDir, notifier.HostImportFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the handed over file stays: %v", err)
	}
	e.stop()
	noSecret(t, "the service log", e.logs.String(), secrets...)
}

func TestTheHostKeepsItsOwnChannelsAndDropsWhatWasHandedOver(t *testing.T) {
	imp, secrets := handedOver(t, "ops")
	own, _ := handedOver(t, "alerts")
	e := startCfg(t, asRoot, func(stateDir string, _ *Config) {
		seedImport(t, stateDir, imp)
		s, err := notifier.OpenHostSettings(stateDir)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Add(own.Channels[0]); err != nil {
			t.Fatal(err)
		}
	})
	var list control.NotifyListResult
	if err := e.do(control.NotifyListCommand, nil, &list); err != nil || len(list.Channels) != 1 || list.Channels[0].Name != "alerts" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if _, err := os.Lstat(filepath.Join(e.stateDir, notifier.HostImportFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the handed over file stays: %v", err)
	}
	e.stop()
	if !strings.Contains(e.logs.String(), "the host has channels already") {
		t.Fatalf("log = %s", e.logs.String())
	}
	noSecret(t, "the service log", e.logs.String(), secrets...)
}

func TestAHandedOverFileOfAnotherFormatStaysAndTheServiceRuns(t *testing.T) {
	doc := `{"schema":2,"channels":[],"credentials":{}}`
	e := startCfg(t, asRoot, func(stateDir string, _ *Config) {
		if err := os.MkdirAll(stateDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(stateDir, notifier.HostImportFile), []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
	})
	var list control.NotifyListResult
	if err := e.do(control.NotifyListCommand, nil, &list); err != nil || len(list.Channels) != 0 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if got, err := os.ReadFile(filepath.Join(e.stateDir, notifier.HostImportFile)); err != nil || string(got) != doc {
		t.Fatalf("file = %q, %v", got, err)
	}
}
