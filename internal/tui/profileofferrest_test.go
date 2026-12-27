package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func TestTheRestOfAProfileShowsOnlyTheWaitingChangesAndNoAssignment(t *testing.T) {
	for lang, want := range map[i18n.Lang][]string{
		i18n.English: {"Run the ticked changes of the profile", "Nothing is assigned again.", "[x] Change 1 of 1", "$ useradd demo-user"},
		i18n.German:  {"Die angehakten Änderungen des Profils ausführen", "Zugewiesen wird nichts erneut.", "[x] Änderung 1 von 1"},
	} {
		h := offerProposals(t, offerText)
		p := demoOffer(t, h)
		p.Order, p.Replaces, p.Open = "0123456789abcdef0123456789abcdef", nil, nil
		p.Changes = p.Changes[1:2]
		p.Changes[0].Number = 1
		m, f := offerModel(t, lang, wideWidth, 40, p, h, `[{"change":1,"result":"applied","journal_id":"20261102T090000-0001"}]`)
		send(m, "y")
		if m.modal == nil {
			t.Fatalf("no sheet: %s", toldFailure(m))
		}
		text := sheetText(m)
		lacks(t, "the approval", text, want...)
		if strings.Contains(text, "write /etc/qhost/profile/role.yaml") {
			t.Errorf("the sheet assigns:\n%s", text)
		}
		if len(f.reqs) != 1 {
			t.Fatalf("read with %v", f.reqs)
		}
	}
}
