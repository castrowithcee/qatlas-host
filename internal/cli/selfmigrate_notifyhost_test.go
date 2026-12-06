package cli

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/hostservice"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

// notifyHost is a host below a temporary root with the deploy service set up and the state folder of the host
// service, and the secrets of the channels of the system deploy service, made up for this test run.
type notifyHost struct {
	root, deployDir, hostDir string
	secrets                  []string
}

func newNotifyHost(t *testing.T) *notifyHost {
	t.Helper()
	root := t.TempDir()
	h := &notifyHost{root: root, deployDir: filepath.Join(root, service.DefaultStateDir), hostDir: filepath.Join(root, hostservice.DefaultStateDir)}
	writeTestFile(t, filepath.Join(root, deploysetup.UnitPath()), "[Unit]\n")
	for _, dir := range []string{h.deployDir, h.hostDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

// addChannel gives the system deploy service a channel with its credentials, the key only for a webhook.
func (h *notifyHost) addChannel(t *testing.T, name, typ string) {
	t.Helper()
	secret, key := "https://hooks.example.test/"+strings.ToLower(rand.Text()), ""
	c := notifier.Channel{Name: name, Type: typ}
	if typ == notifier.TypeTelegram {
		secret, c.ChatID = rand.Text(), "-1001"
	} else {
		key = rand.Text()
	}
	c, err := notifier.Validate(c, &notifier.Secrets{Secret: secret, Key: key})
	if err != nil {
		t.Fatal(err)
	}
	s, err := notifier.OpenSettings(h.deployDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Add(c); err != nil {
		t.Fatal(err)
	}
	store, err := credentials.Open(h.deployDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Set(notifier.SecretName(name), secret); err != nil {
		t.Fatal(err)
	}
	h.secrets = append(h.secrets, secret)
	if key != "" {
		if err := store.Set(notifier.KeyName(name), key); err != nil {
			t.Fatal(err)
		}
		h.secrets = append(h.secrets, key)
	}
}

// files maps every file below dir to its content.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		out[strings.TrimPrefix(p, dir)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (h *notifyHost) migrate(t *testing.T) (string, error) {
	t.Helper()
	var report bytes.Buffer
	_, err := runTransitions(context.Background(), h.root, []transition{notifyHostTransition}, &report)
	for _, s := range h.secrets {
		if strings.Contains(report.String(), s) || (err != nil && strings.Contains(err.Error(), s)) {
			t.Fatalf("a credential is in the report or the error: %q, %v", report.String(), err)
		}
	}
	return report.String(), err
}

func (h *notifyHost) follows(t *testing.T) bool {
	t.Helper()
	f, err := notifier.OpenFollow(h.deployDir)
	if err != nil {
		t.Fatal(err)
	}
	on, err := f.FollowsHost()
	if err != nil {
		t.Fatal(err)
	}
	return on
}

func TestNotifyHostTransitionHandsTheChannelsToTheHostAndLeavesTheInstanceFiles(t *testing.T) {
	h := newNotifyHost(t)
	h.addChannel(t, "ops", notifier.TypeWebhook)
	h.addChannel(t, "chat", notifier.TypeTelegram)
	before := files(t, h.deployDir)
	report, err := h.migrate(t)
	if err != nil || !strings.Contains(report, "handed 2 channels") {
		t.Fatalf("report %q, %v", report, err)
	}
	if !h.follows(t) {
		t.Fatal("the system deploy service does not follow the host")
	}
	after := files(t, h.deployDir)
	delete(after, "/"+notifier.FollowFile)
	delete(after, "/"+notifier.FollowFile+".lock")
	if !maps.Equal(before, after) {
		t.Fatalf("the files of the instance changed:\n%v\nwant\n%v", after, before)
	}
	imp, err := notifier.ReadHostImport(h.hostDir)
	if err != nil || len(imp.Channels) != 2 || len(imp.Credentials) != 3 {
		t.Fatalf("handed over %d channels and %d credentials, %v", len(imp.Channels), len(imp.Credentials), err)
	}
	for _, s := range h.secrets {
		if !slices.Contains(slices.Collect(maps.Values(imp.Credentials)), s) {
			t.Fatal("a credential of the instance was not handed over")
		}
	}
	if report, err := h.migrate(t); err != nil || !strings.Contains(report, "already recorded") {
		t.Fatalf("repeat: %q, %v", report, err)
	}
}

func TestNotifyHostTransitionSkipsAHostWithChannels(t *testing.T) {
	h := newNotifyHost(t)
	h.addChannel(t, "ops", notifier.TypeWebhook)
	host, err := notifier.OpenHostSettings(h.hostDir)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := notifier.Validate(notifier.Channel{Name: "alerts", Type: notifier.TypeTelegram, ChatID: "-1002"}, &notifier.Secrets{Secret: rand.Text()})
	if err := host.Add(c); err != nil {
		t.Fatal(err)
	}
	if report, err := h.migrate(t); err != nil || !strings.Contains(report, "already present") {
		t.Fatalf("report %q, %v", report, err)
	}
	h.wantUntouched(t)
}

func TestNotifyHostTransitionChangesNothingWithoutChannelsOrDeployService(t *testing.T) {
	h := newNotifyHost(t)
	if _, err := h.migrate(t); err != nil {
		t.Fatal(err)
	}
	h.wantUntouched(t)

	h = newNotifyHost(t)
	h.addChannel(t, "ops", notifier.TypeWebhook)
	if err := os.Remove(filepath.Join(h.root, deploysetup.UnitPath())); err != nil {
		t.Fatal(err)
	}
	if _, err := h.migrate(t); err != nil {
		t.Fatal(err)
	}
	h.wantUntouched(t)
}

// A failure after the hand over takes the whole step back, and its message holds no credential.
func TestNotifyHostTransitionThatFailsIsTakenBack(t *testing.T) {
	h := newNotifyHost(t)
	h.addChannel(t, "ops", notifier.TypeWebhook)
	if err := os.Mkdir(filepath.Join(h.deployDir, notifier.FollowFile+".lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := h.migrate(t); err == nil {
		t.Fatal("the step did not fail")
	}
	h.wantUntouched(t)
}

func (h *notifyHost) wantUntouched(t *testing.T) {
	t.Helper()
	for _, p := range []string{filepath.Join(h.deployDir, notifier.FollowFile), filepath.Join(h.hostDir, notifier.HostImportFile)} {
		if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s: %v", p, err)
		}
	}
}
