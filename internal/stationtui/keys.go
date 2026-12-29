package stationtui

import (
	"slices"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/controlview"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

const (
	actRekey      kittui.ActionID = "stationrekey"
	actPassphrase kittui.ActionID = "passphrase"
	actHost       kittui.ActionID = "managehost"
)

// The pages of the key table.
const (
	onControl = string(areaControl) + "/control"
	onGeneral = string(areaPlatform) + "/general"
)

func (m *model) pageKeys() *kittui.Keymap { return m.keys.Page(string(m.area) + "/" + string(m.tab())) }

var moves = []kittui.ActionID{tuiparts.ActUp, tuiparts.ActDown, tuiparts.ActPageUp, tuiparts.ActPageDown, tuiparts.ActFirst, tuiparts.ActLast}

// keyTable is the key table of the interface. The keys of the view are those it has in the interface of a host.
func keyTable(host bool) []kittui.Action {
	table := tuiparts.CommonActions()
	add := func(pages []string, actions ...kittui.Action) {
		for _, a := range actions {
			a.Pages = pages
			table = append(table, a)
		}
	}
	add(nil, tuiparts.Std(kittui.ActionLock, kittui.TextKeyLock), tuiparts.Std(kittui.ActionMenu, kittui.TextKeyMenu),
		tuiparts.Std(kittui.ActionSave, tuiparts.TextKeySave), tuiparts.Std(kittui.ActionUpdate, textKeyUpdate),
		tuiparts.Act(tuiparts.ActNext, kittui.LevelMove, tuiparts.TextKeyNext, "tab"),
		tuiparts.Act(tuiparts.ActPrev, kittui.LevelMove, tuiparts.TextKeyPrev, "shift+tab"),
		tuiparts.Act(tuiparts.ActToggle, kittui.LevelMove, tuiparts.TextKeyTick, "space"),
		tuiparts.Act(tuiparts.ActYes, kittui.LevelConfirm, tuiparts.TextAnswerYes, "y"),
		tuiparts.Act(tuiparts.ActNo, kittui.LevelConfirm, tuiparts.TextAnswerCancel, "n", "esc"),
		tuiparts.SidebarAction())
	if host {
		add(nil, tuiparts.Act(actHost, kittui.LevelLetter, textKeyHost, "H"))
	}
	add([]string{tuiparts.MessagesPage}, tuiparts.Std(kittui.ActionDelete, kittui.TextInboxRemove), tuiparts.RemoveAllAction())
	add([]string{onControl}, slices.Concat(controlview.OwnKeys(), controlview.SharedKeys(), []kittui.Action{
		tuiparts.Std(kittui.ActionNew, controlview.TextKeyPair), tuiparts.Std(kittui.ActionCopy, kittui.TextKeyCopy),
		tuiparts.Act(actRekey, kittui.LevelLetter, controlview.TextKeyRekey, "K"),
		tuiparts.Act(actPassphrase, kittui.LevelLetter, textKeyPassphrase, "P")})...)
	for i, a := range table {
		if _, ok := explains[a.ID]; ok {
			table[i].Explain = tuiparts.ExplainID(a.ID)
		}
	}
	return table
}
