package controlview

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// admissionStates are the states a list may name for a host, but those only a proposal under way has.
var admissionStates = []string{control.ProposalOpen, control.ProposalApproving, control.ProposalApplied, control.ProposalRejected, control.ProposalFailed, control.ProposalWithdrawn,
	control.ProposalExpired, control.ProposalUnknown, control.DeviceNotProposed, control.DeviceNotRead, control.DeviceUnclear, control.DeviceTokenOnly}

func TestEveryStandOfADeviceHasAWordAndANextStepInBothLanguages(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		m := newView(t, lang)
		check := func(what string, s deviceStand, step bool) {
			t.Helper()
			all := s.word + s.why + s.next
			if s.word == "" || step && s.next == "" || strings.Contains(all, "%!") || strings.Contains(all, "{") || strings.Contains(all, "control.") {
				t.Errorf("%s %s: %+v", lang, what, s)
			}
		}
		for _, state := range admissionStates {
			check("waiting "+state, m.admissionStand(state), true)
			check("proposed "+state, m.proposedStand(deviceRow{State: state, Code: ""}), state != control.ProposalApplied && state != control.ProposalApproving && state != control.DeviceNotProposed)
			check("skipped "+state, m.listedStand(deviceRow{State: state, Outcome: control.DeviceHostSkipped}), true)
		}
		for _, code := range append([]string{control.CodeRelayDenied, "a-code-of-a-later-version"}, ctlCodes...) {
			check("code "+code, m.proposedStand(deviceRow{State: control.DeviceNotRead, Code: code, Reason: "host said so"}), true)
			check("reason "+code, m.importedStand(deviceRow{State: control.ProposalOpen, Code: code}), true)
		}
	}
}

func TestADeviceRefusedByTheHostShowsWhatTheHostSaidAsTextOnly(t *testing.T) {
	m := newView(t, i18n.English)
	s := m.proposedStand(deviceRow{State: control.DeviceNotProposed, Code: control.CodeCoupledRefused, Reason: "the name is taken\x1b[31m"})
	if !strings.Contains(s.why, "the name is taken") || strings.Contains(s.why, "\x1b") || !strings.Contains(s.next, "another name") {
		t.Fatalf("stand = %+v", s)
	}
}

func TestHostsThatStandAlikeShareOneNextStep(t *testing.T) {
	m := newView(t, i18n.English)
	lines := standLines(m.Text(), []deviceRow{{Name: "a", State: control.ProposalOpen}, {Name: "b", State: control.DeviceNotProposed}, {Name: "c", State: control.ProposalOpen}}, m.proposedStand)
	var steps, together int
	for _, l := range lines {
		if strings.HasPrefix(l.Text, "Next step") {
			steps++
		}
		if l.Text == "open: a, c" && l.Style == kittui.StyleWarn {
			together++
		}
	}
	if steps != 1 || together != 1 {
		t.Fatalf("lines = %+v", lines)
	}
}
