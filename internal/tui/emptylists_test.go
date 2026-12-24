package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// An empty list says how it fills, and every key it names is written out.
func TestEmptyListsNameTheNextStep(t *testing.T) {
	ids := []kittui.TextID{textGrantsNone, textHooksNone, textPropEmpty, textHostPropEmpty, textRunsEmpty, textOvNoRuns, textCtEmpty, textCtEngineEmpty, textCtNoneOfStack, textInboxEmpty, textSetupBody}
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		m := newTestModel(t, lang, demoBackend(), wideWidth, 30)
		for _, id := range ids {
			if text := m.text.Lookup(id); strings.Count(text, ". ") == 0 || strings.ContainsAny(text, "{}") {
				t.Errorf("%s: %q names no next step", id, text)
			}
		}
	}
}

// No empty state sends to the command line for a step the interface offers.
func TestEmptyStatesNameNoCommand(t *testing.T) {
	ids := []kittui.TextID{textSetupBody, textDownDoctor}
	for id := range buildCatalog()[i18n.English] {
		if strings.HasSuffix(string(id), ".empty") {
			ids = append(ids, id)
		}
	}
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		for _, id := range ids {
			if text := buildCatalog()[lang][id]; strings.Contains(text, "qhost ") {
				t.Errorf("%s: %q names a command", id, text)
			}
		}
	}
}

// Backups > Targets without a target shows the empty state and nothing that explains the area.
func TestBackupTargetsEmptyState(t *testing.T) {
	m, _ := backupModel(t, i18n.English, wideWidth, 30, backuptarget.State{}, "")
	out := m.render()
	has(t, m, "No target yet.")
	if strings.Contains(out, "systemd-creds") || strings.Contains(out, "restic or borg") {
		t.Errorf("the empty page explains the area:\n%s", out)
	}
}
