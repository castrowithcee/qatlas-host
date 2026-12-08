package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/client"
)

var downCauses = map[string]error{
	"notrunning": fmt.Errorf("dial: %w", client.ErrNotRunning),
	"refused":    fmt.Errorf("dial: %w", localipc.ErrRefused),
}

// downModel is the interface on a host whose deploy service is set up and answered until it stopped answering for
// the reason cause; the refresh that finds it has run.
func downModel(t *testing.T, lang i18n.Lang, d *fakeDeploy, euid, width, rows int, cause error) (*Model, *fakeBackend) {
	t.Helper()
	d.installed = true
	m, b := deployModel(t, lang, d, euid, width, rows, true)
	b.statusErr = cause
	drain(m, m.reload())
	return m, b
}

func TestUnreachableServiceShowsTheCauseInEveryDockerArea(t *testing.T) {
	want := map[string]map[i18n.Lang][]string{
		"notrunning": {
			i18n.English: {"is set up, but it is not running", "O opens the findings", "journalctl -u qhost-deploy"},
			i18n.German:  {"ist eingerichtet, läuft aber nicht", "O öffnet die Befunde", "journalctl -u qhost-deploy"},
		},
		"refused": {
			i18n.English: {"refused this connection", "O opens the findings", "Host > Log"},
			i18n.German:  {"diese Verbindung abgelehnt", "O öffnet die Befunde", "Host > Protokoll"},
		},
	}
	for name, cause := range downCauses {
		for lang, texts := range want[name] {
			for _, area := range []string{"go:stacks", "go:runs", "go:containers", "go:proposals"} {
				m, _ := downModel(t, lang, newFakeDeploy(), 1000, wideWidth, goldenRows, cause)
				send(m, area)
				containsFlat(t, m, texts...)
				if strings.Contains(m.render(), "cannot talk to the service") {
					t.Errorf("%s area %s shows the raw error:\n%s", name, area, m.render())
				}
			}
		}
	}
}

func TestUnreachableServiceKeepsSettingsAndSystemUsable(t *testing.T) {
	m, _ := downModel(t, i18n.English, newFakeDeploy(), 1000, wideWidth, 40, downCauses["refused"])
	send(m, "go:system")
	if screen := m.render(); strings.Contains(screen, "O opens the findings") || !strings.Contains(screen, "cleo") {
		t.Fatalf("the System area is hidden by the cause:\n%s", screen)
	}
	send(m, "go:settings")
	if strings.Contains(m.render(), "O opens the findings") {
		t.Fatalf("the Settings area is hidden by the cause:\n%s", m.render())
	}
}

// Failures that say nothing about the service not answering stay errors of the message line.
func TestOtherFailuresAreNoUnreachableService(t *testing.T) {
	m, _ := downModel(t, i18n.English, newFakeDeploy(), 1000, wideWidth, goldenRows, errors.New("boom"))
	if m.down != downNone || strings.Contains(m.render(), "O opens the findings") {
		t.Fatalf("an unrelated failure shows the repair:\n%s", m.render())
	}
}

// Without any deploy service the cause is the setup, as before.
func TestRefusedChannelWithoutAServiceIsNoRepair(t *testing.T) {
	m, _ := deployModel(t, i18n.English, newFakeDeploy(), 1000, wideWidth, goldenRows, true)
	m.deploy.(*fakeDeploy).installed = false
	m.backend.(*fakeBackend).statusErr = downCauses["refused"]
	drain(m, m.reload())
	if m.down != downNone || m.setupShown() {
		t.Fatalf("a host without a service offers the repair:\n%s", m.render())
	}
}

func TestGoldenUnreachableService(t *testing.T) {
	for cause, err := range downCauses {
		for name, lang := range goldenLangs {
			for size, wh := range setupSizes {
				t.Run(cause+"."+name+"."+size, func(t *testing.T) {
					m, _ := downModel(t, lang, newFakeDeploy(), 1000, wh[0], wh[1], err)
					screen := m.render()
					checkScreen(t, screen, wh[0], wh[1])
					checkGolden(t, "deploy.down."+cause+"."+name+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}
