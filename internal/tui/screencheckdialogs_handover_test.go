package tui

import (
	"errors"
	"slices"
	"testing"
)

// The effects below are invented and shaped like what the first command of an approval writes to standard error.
const (
	hovExportEffect = "Proposal p-0030, kind stack-handover-export, from station office, submitted 2026-10-30 15:00, expires 2026-11-06 15:00:\n" +
		"  handover: m-00000000000000000000000000000001\n  stack:    shop\n  station:  office leads the handover and carries the archive, which it cannot read\n" +
		"  target:   host-b (the name the control station gives it; nothing proves it)\n" +
		"Move check:\n  data: ok, 2 volumes\n  ports: ok\nEffect: the stack stops, is exported for that key and stays stopped until it runs on the target.\n"
	hovImportEffect = "Proposal p-0031, kind stack-handover-import, from station office, submitted 2026-10-30 14:00, expires 2026-11-06 14:00:\n" +
		"  handover: m-00000000000000000000000000000002\n  stack:    shop\n  source:   host-a (the name the control station gives it; nothing proves it)\n" +
		"Preview of the import:\n  folder: /srv/shop\n  route: shop.example.test\n  port 8080/tcp\n  warning: the image shop:1 is pulled again\n"
	hovRemoveEffect = "Proposal p-0032, kind stack-handover-remove, from station office, submitted 2026-10-30 13:00, expires 2026-11-06 13:00:\n" +
		"  stack:    shop\n  target:   host-b (the name the control station gives it; nothing proves it)\n" +
		"Goes:\n  container shop-web-1\n  volume shop-data\nStays:\n" + hovPortLine + "\n"
)

// handoverEffectOpen opens the effect of the proposal at row after the keys that read it; the first command ends with
// the effect on standard error as the real one does.
func handoverEffectOpen(row int, effect string, more ...string) func(*testing.T, *Model) {
	return func(_ *testing.T, m *Model) {
		personHost(m)
		m.root = (&fakeRoot{stderr: effect + "Effect fingerprint: " + hovEffectFP + "\n", runErr: errors.New("exit status 2")}).hook()
		send(m, seq(keys("go:proposals"), slices.Repeat(keys("down"), row), keys("enter", "y", "y"), more)...)
	}
}

// handoverDialogCases are the sheets of the effect of the three proposals, the forms of the import and of the removal
// and the form that ends a handover.
func handoverDialogCases() []screenCase {
	return []screenCase{
		{id: "title:title.hovexport", window: true, backend: handoverBackend, open: handoverEffectOpen(hovFirstRow, hovExportEffect)},
		{id: "title:title.hovimport", window: true, backend: handoverBackend, open: func(t *testing.T, m *Model) {
			personHost(m)
			m.root = (&fakeRoot{stderr: hovImportEffect + "Effect fingerprint: " + hovEffectFP + "\n", runErr: errors.New("exit status 2")}).hook()
			send(m, seq(keys("go:proposals"), slices.Repeat(keys("down"), hovFirstRow+1), keys("enter", "y", "ctrl+s", "y"))...)
		}},
		{id: "title:title.hovimportinto", window: true, backend: handoverBackend, open: dialog(seq(keys("go:proposals"), slices.Repeat(keys("down"), hovFirstRow+1), keys("enter", "y"))...)},
		{id: "title:title.hovremove", window: true, backend: handoverBackend, open: handoverEffectOpen(hovFirstRow+2, hovRemoveEffect)},
		{id: "title:title.hovremovename", window: true, backend: handoverBackend, open: handoverEffectOpen(hovFirstRow+2, hovRemoveEffect, "y")},
		{id: "title:title.hovresolve", window: true, backend: handoverBackend, open: dialog(seq(keys("go:proposals"), slices.Repeat(keys("down"), hovFirstRow+4), keys("enter", "y"))...)},
	}
}
