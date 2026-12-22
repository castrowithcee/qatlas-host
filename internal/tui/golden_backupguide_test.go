package tui

import (
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

// The goldens of the page that leads through the restore of a host: 80x24 and 120x40, in English and German.
func TestGoldenBackupGuide(t *testing.T) {
	middle, fresh := guideMiddle(), guideReport()
	for name, open := range map[string]func(*testing.T, *Model){
		"overview":  guideOpen(middle, ""),
		"snapshot":  guideOpen(guideUnstarted(), guided.StepSnapshot, "enter"),
		"compare":   guideOpen(fresh, guided.StepCompare, "enter"),
		"oldserver": guideOpen(fresh, guided.StepOldOff, "enter"),
		"entries":   guideOpen(fresh, guided.StepPackages),
		"stacks":    guideOpen(fresh, guided.StepStacks, "down"),
		"ask":       guideOpen(fresh, guided.StepFirewall, "enter"),
		"vault":     guideOpen(fresh, guided.StepQhost, "enter"),
		"result":    guideOpen(middle, guided.StepPackages),
		"failed":    guideOpen(middle, guided.StepRecipes),
		"waiting":   guideOpen(middle, guided.StepFirewall),
		"reboot":    guideOpen(fresh, guided.StepReboot, "enter"),
	} {
		goldenGuide(t, "backups.whole."+name, open)
	}
	goldenGuide(t, "overview.restore", func(_ *testing.T, m *Model) { m.offerRestore(pendingRestore) })
	restore := securedBasics()
	restore.RestoreOffer, restore.AreasOpen = true, false
	goldenGuide(t, "security.setup.restore", setupOpen(1001, &fakeSetup{st: restore}, func(*testing.T, *Model) {}))
	goldenGuide(t, "backups.whole.unusable", func(t *testing.T, m *Model) {
		guideOpen(fresh, "")(t, m)
		m.root = (&fakeRoot{runErr: errors.New("exit status 1"), stderr: "qhost: config-invalid: the progress of the guided restore cannot be used: it is damaged\n"}).hook()
		send(m, "R")
	})
	goldenGuide(t, "backups.whole.start", func(t *testing.T, m *Model) {
		personHost(m)
		send(m, "tab:backups/whole", "down")
	})
}

func goldenGuide(t *testing.T, prefix string, open func(*testing.T, *Model)) {
	t.Helper()
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(prefix+"."+name+"."+size, func(t *testing.T) {
				m := newTestModel(t, lang, demoBackend(), dim[0], dim[1])
				open(t, m)
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}
