package tui

import (
	"errors"
	"slices"
	"testing"
)

// goldenHandover checks a screen of the approval of a handover, as a person without root sees it: the first command
// ends with effect on standard error.
func goldenHandover(t *testing.T, prefix, effect string, keys ...string) {
	t.Helper()
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m, f := sudoProposalAt(t, lang, handoverBackend(), 0, nil, dim[0], dim[1])
				send(m, "esc")
				f.stderr, f.runErr = effect+"Effect fingerprint: "+hovEffectFP+"\n", errors.New("exit status 2")
				send(m, keys...)
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func rowKeys(row int, more ...string) []string {
	return seq(keys("go:proposals"), slices.Repeat(keys("down"), row), keys("enter"), more)
}

func TestGoldenHandoverList(t *testing.T) {
	goldenHandover(t, "handover.list", "", "go:proposals")
}

func TestGoldenHandoverExportEffect(t *testing.T) {
	goldenHandover(t, "handover.export", hovExportEffect, rowKeys(hovFirstRow, "y", "y")...)
}

func TestGoldenHandoverExportRun(t *testing.T) {
	goldenHandover(t, "handover.export.run", hovExportEffect, rowKeys(hovFirstRow, "y", "y", "y")...)
}

func TestGoldenHandoverImportPlace(t *testing.T) {
	goldenHandover(t, "handover.import.place", "", rowKeys(hovFirstRow+1, "y")...)
}

func TestGoldenHandoverImportEffect(t *testing.T) {
	goldenHandover(t, "handover.import", hovImportEffect, rowKeys(hovFirstRow+1, "y", "ctrl+s", "y")...)
}

func TestGoldenHandoverRemoveEffect(t *testing.T) {
	goldenHandover(t, "handover.remove", hovRemoveEffect, rowKeys(hovFirstRow+2, "y", "y")...)
}

func TestGoldenHandoverRemoveName(t *testing.T) {
	goldenHandover(t, "handover.remove.name", hovRemoveEffect, rowKeys(hovFirstRow+2, "y", "y", "y")...)
}

func TestGoldenHandoverNeedsAdminTarget(t *testing.T) {
	goldenHandover(t, "handover.needsadmin", "", rowKeys(hovFirstRow+4)...)
}

func TestGoldenHandoverNeedsAdminSource(t *testing.T) {
	goldenHandover(t, "handover.needsadmin.source", "", rowKeys(hovFirstRow+5)...)
}

func TestGoldenHandoverResolve(t *testing.T) {
	goldenHandover(t, "handover.resolve", "", rowKeys(hovFirstRow+4, "y")...)
}
