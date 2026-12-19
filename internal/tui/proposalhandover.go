package tui

import (
	"slices"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The texts of the proposals of a handover, which the command line shows and approves.
const (
	textPropKindHandoverExport kittui.TextID = "prop.kind.handoverexport"
	textPropKindHandoverImport kittui.TextID = "prop.kind.handoverimport"
	textPropKindHandoverRemove kittui.TextID = "prop.kind.handoverremove"
	textPropHandoverCLI        kittui.TextID = "prop.handover.cli"
)

var proposalHandoverTexts = map[kittui.TextID][2]string{
	textPropKindHandoverExport: {"stack handover: export", "Stack-Übergabe: Export"},
	textPropKindHandoverImport: {"stack handover: import", "Stack-Übergabe: Import"},
	textPropKindHandoverRemove: {"stack handover: removal", "Stack-Übergabe: Entfernen"},
	textPropHandoverCLI: {
		"A control station leads the handover of a stack. See its whole effect and approve it at the command line: sudo qhost proposal approve %s",
		"Eine Control station führt die Übergabe eines Stacks. Die volle Wirkung zeigt die Befehlszeile, dort gibst du auch frei: sudo qhost proposal approve %s",
	},
}

// notHere says where the open proposal of a handover is shown and approved; for any other kind it is the text other.
func (m *Model) notHere(other kittui.TextID) string {
	if slices.Contains(control.HandoverProposalKinds(), m.pv.info.Kind) {
		return m.text.Lookup(textPropHandoverCLI, m.pv.id)
	}
	return m.text.Lookup(other)
}
