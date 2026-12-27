package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
)

var wantSelfUpdate = []string{"update", "--confirm", "--yes", "--output", "json"}

// selfUpdateModel is the interface of the administrator ada without root, whose check answers st and err.
func selfUpdateModel(t *testing.T, st SelfUpdateStatus, err error, report string) (*Model, *fakeRoot) {
	t.Helper()
	m, f := sudoStackModel(t, i18n.English, demoBackend(), wideWidth, 60)
	f.reports = func([]string) string { return report }
	m.selfCheck = func(context.Context) (SelfUpdateStatus, error) { return st, err }
	return m, f
}

func TestSelfUpdateKeysAreTheStandardOnes(t *testing.T) {
	keys, err := kittui.NewKeymap(keyTable(), kittui.CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]kittui.ActionID{"U": actSelfUpdate, "u": actUpdate, "G": actCheck} {
		if id, ok := keys.Page(onStacks).Match(keyMsg(key), kittui.InputNavigation); !ok || id != want {
			t.Errorf("key %s runs %q (found %v), want %q", key, id, ok, want)
		}
	}
	if actSelfUpdate != kittui.ActionUpdate {
		t.Errorf("U runs %q, want the standard update action", actSelfUpdate)
	}
}

func TestSelfUpdateWithoutNewerVersionSaysSo(t *testing.T) {
	m, f := selfUpdateModel(t, SelfUpdateStatus{Installed: "1.2.0", Latest: "1.2.0"}, nil, "")
	send(m, "U")
	if m.modal != nil || len(f.reqs) != 0 || !strings.Contains(toldResult(m), "Qatlas Host 1.2.0 is up to date") {
		t.Fatalf("modal %v, requests %v, result %q", m.modal != nil, f.reqs, toldResult(m))
	}
}

func TestSelfUpdateInstallsAfterTheQuestionAndOffersToQuit(t *testing.T) {
	m, f := selfUpdateModel(t, SelfUpdateStatus{Installed: "1.2.0", Latest: "1.3.0", Available: true}, nil,
		`{"previous":"1.2.0","version":"1.3.0","updated":true,"restarted":true}`)
	send(m, "U")
	screen := flat(m.render())
	for _, want := range []string{"Update Qatlas Host from 1.2.0 to 1.3.0?", "downloads a release from GitHub", "deploy service restarts"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the question lacks %q:\n%s", want, m.render())
		}
	}
	if !shows(m.render(), "sudo qhost "+strings.Join(wantSelfUpdate, " ")) || len(f.reqs) != 0 {
		t.Fatalf("no exact command, or sudo ran before y (%v):\n%s", f.reqs, m.render())
	}
	send(m, "y")
	if got := commandsOf(f); len(got) != 1 || !slices.Equal(got[0], wantSelfUpdate) {
		t.Fatalf("commands %v, want %v", got, wantSelfUpdate)
	}
	screen = flat(m.render())
	for _, want := range []string{"Qatlas Host is now at version 1.3.0", "Restart the interface"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the result lacks %q:\n%s", want, m.render())
		}
	}
	if cmd := press(m, "y"); !isQuit(cmd) {
		t.Error("y does not quit")
	}
}

func TestSelfUpdateAsRootRunsWithoutSudo(t *testing.T) {
	m, f := selfUpdateModel(t, SelfUpdateStatus{Installed: "1.2.0", Latest: "1.3.0", Available: true}, nil,
		`{"version":"1.3.0","updated":true}`)
	m.euid = func() int { return 0 }
	f.root = true
	send(m, "U")
	if screen := m.render(); strings.Contains(screen, "sudo") || !shows(screen, "qhost "+strings.Join(wantSelfUpdate, " ")) {
		t.Fatalf("the question names sudo or lacks the command:\n%s", screen)
	}
	send(m, "y")
	if got := commandsOf(f); len(got) != 1 || !slices.Equal(got[0], wantSelfUpdate) {
		t.Fatalf("commands %v, want %v", got, wantSelfUpdate)
	}
}

func TestSelfUpdateDeclinedRunsNothing(t *testing.T) {
	m, f := selfUpdateModel(t, SelfUpdateStatus{Installed: "1.2.0", Latest: "1.3.0", Available: true}, nil, "")
	send(m, "U", "n")
	if m.modal != nil || len(f.reqs) != 0 {
		t.Fatalf("modal %v, requests %v", m.modal != nil, f.reqs)
	}
}

func TestSelfUpdateFailures(t *testing.T) {
	t.Run("check", func(t *testing.T) {
		m, f := selfUpdateModel(t, SelfUpdateStatus{}, errors.New("release server unreachable"), "")
		send(m, "U")
		if m.modal != nil || len(f.reqs) != 0 || !strings.Contains(toldFailure(m), "release server unreachable") {
			t.Fatalf("modal %v, requests %v, failure %q", m.modal != nil, f.reqs, toldFailure(m))
		}
	})
	t.Run("install", func(t *testing.T) {
		m, _ := selfUpdateModel(t, SelfUpdateStatus{Installed: "1.2.0", Latest: "1.3.0", Available: true}, nil, "")
		send(m, "U", "y")
		if toldFailure(m) == "" || strings.Contains(flat(m.render()), "Restart the interface") {
			t.Fatalf("failure %q, screen:\n%s", toldFailure(m), m.render())
		}
	})
	t.Run("no check", func(t *testing.T) {
		m, _ := selfUpdateModel(t, SelfUpdateStatus{}, nil, "")
		m.selfCheck = nil
		send(m, "U")
		if !strings.Contains(toldNotice(m), "cannot check") {
			t.Fatalf("notice %q", toldNotice(m))
		}
	})
}

// After the installation the deploy service restarts: a refresh that fails then is no error and no outage, it says
// that the interface has to be restarted.
func TestRefreshFailureAfterInstallingShowsTheRestartHint(t *testing.T) {
	m, _ := selfUpdateModel(t, SelfUpdateStatus{Installed: "1.2.0", Latest: "1.3.0", Available: true}, nil,
		`{"version":"1.3.0","updated":true}`)
	b := m.backend.(*fakeBackend)
	send(m, "U", "y", "esc")
	b.statusErr = fmt.Errorf("dial: %w", client.ErrNotRunning)
	load(t, m)
	screen := shown(m)
	if toldFailure(m) != "" || strings.Contains(screen, "error:") || !strings.Contains(screen, "Qatlas Host 1.3.0 is installed") {
		t.Fatalf("failure %q, screen:\n%s", toldFailure(m), m.render())
	}
	b.statusErr = nil
	load(t, m)
	if screen = shown(m); !strings.Contains(screen, "demo-stack") || !strings.Contains(screen, "Qatlas Host 1.3.0 is installed") {
		t.Fatalf("a good refresh lost the rows or the hint:\n%s", m.render())
	}
}
