package tui

import (
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// The choice of the invitation between a station whose every change needs an approval and one of an own server,
// which gets the permissions of every group with the invitation.

const (
	approveEvery = "every"
	approveOwn   = "own"
)

func approveField() kittui.FormField {
	return choiceField("approve", textFieldStationApprove, textHintStationApprove,
		[]kittui.Choice{choice(approveEvery, textApproveEvery), choice(approveOwn, textApproveOwn)}, approveEvery)
}

// resetOwnServer switches Own server off again whenever the role changed, so that it is never carried over to a role
// the person has not chosen it for.
func (m *Model) resetOwnServer() {
	f := m.set.form
	if f == nil || f.kind != formStationInvite {
		return
	}
	role := string(f.form.Values()["role"].Choice)
	if role != f.station {
		f.station = role
		_ = f.form.SetValue("approve", kittui.FormValue{Choice: approveEvery})
	}
}

// inviteConsequence is what follows from the invitation, the consequence of Own server first.
func (m *Model) inviteConsequence(own ownServerAsk, role string, keep bool) string {
	keepText := textWhatStationKeepNo
	if keep {
		keepText = textWhatStationKeepYes
	}
	consequence := m.text.Lookup(textWhatStationInvite, stationKeysFile(role)) + " " + m.text.Lookup(keepText)
	if own.arg != "" {
		return own.consequence + " " + consequence
	}
	return consequence
}

// ownServerAsk is the part of the question of an invitation with Own server: the lines of every group, the sentence of
// the consequence and the argument that names exactly the groups shown, so that a newer program behind sudo gives no
// more. Own server without the role propose is refused by the form.
type ownServerAsk struct {
	lead        []kittui.DialogLine
	consequence string
	arg         string
}

func (m *Model) ownServerInvite(role string, values map[kittui.FieldID]kittui.FormValue) (ownServerAsk, bool) {
	if string(values["approve"].Choice) != approveOwn {
		return ownServerAsk{}, true
	}
	if role != pairtoken.RolePropose {
		return ownServerAsk{}, false
	}
	groups := stationperms.Groups()
	lines := make([]string, len(groups))
	for i, g := range groups {
		lines[i] = g + ": " + m.text.Lookup(permGroupText(g))
	}
	return ownServerAsk{lead: dialogLines(lines), consequence: m.text.Lookup(textWhatOwnServer),
		arg: "--own-server=" + strings.Join(groups, ",")}, true
}
