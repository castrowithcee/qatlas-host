package tui

import (
	"slices"
	"strconv"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// sheetPicks are the entries of a sheet that a person switches on and off one by one: tab and shift+tab mark an entry,
// space switches the marked one, and a click on its heading does both. An entry is never switched while it is out of
// sight: the key shows it first.
type sheetPicks struct {
	// at is the marked entry, -1 before the first one is marked.
	at     int
	toggle func(i int)
	// next is the label of the key that marks the next entry.
	next kittui.TextID
	// rows are the lines of the body that show the entries; the body fills them whenever it is drawn.
	rows []pickRow
}

// pickRow is where an entry stands in the body: its heading line and its height with all that belongs to it.
type pickRow struct{ top, height int }

const pickItem = "pick:"

// hints are the keys of the sheet: its answers and those of its entries.
func (md *modal) hints() []kittui.Hint {
	hints := md.dialog.Hints()
	if md.picks != nil {
		hints = append(hints, kittui.Hint{Action: actToggle, Label: textKeyTick}, kittui.Hint{Action: actNext, Label: md.picks.next})
	}
	return hints
}

// sheetLines are the question of the sheet and its body.
func (m *Model) sheetLines(width int) []string {
	md := m.modal
	lines := m.questionLines(md.question, md.consequence, width, md.yes != nil)
	md.bodyAt = len(lines)
	return append(lines, md.body(width)...)
}

func (md *modal) pickAction(id kittui.ActionID) bool {
	return md.picks != nil && (id == actToggle || id == actNext)
}

// pick runs a key of the entries; false for any other key.
func (md *modal) pick(id kittui.ActionID) bool {
	p := md.picks
	if p == nil || len(p.rows) == 0 {
		return false
	}
	switch id {
	case actNext:
		p.at = (p.at + 1) % len(p.rows)
	case actPrev:
		p.at = (max(p.at, 0) + len(p.rows) - 1) % len(p.rows)
	case actToggle:
		if p.at >= 0 && md.headShown(p.at) {
			p.toggle(p.at)
		}
		p.at = max(p.at, 0)
	default:
		return false
	}
	md.showPick(p.at)
	return true
}

func (md *modal) headShown(i int) bool {
	y := md.bodyAt + md.picks.rows[i].top - md.view.Offset()
	return y >= 0 && y < md.rows
}

// showPick scrolls so far that the entry is in sight as a whole, or from its heading on.
func (md *modal) showPick(i int) {
	r := md.picks.rows[i]
	if first, top := md.bodyAt+r.top, md.view.Offset(); first < top || first+r.height > top+md.rows {
		md.view.SetOffset(first)
	}
}

// clickPick switches the entry whose heading was clicked; false for a click on anything else.
func (md *modal) clickPick(item string) bool {
	number, ok := strings.CutPrefix(item, pickItem)
	i, err := strconv.Atoi(number)
	if !ok || err != nil || md.picks == nil || i < 0 || i >= len(md.picks.rows) {
		return false
	}
	md.picks.at = i
	md.picks.toggle(i)
	return true
}

// pickTargets are the clicks on the headings of the entries, counted from the first line of the sheet.
func (md *modal) pickTargets(width int) []kittui.Target {
	if md.picks == nil {
		return nil
	}
	targets := make([]kittui.Target, len(md.picks.rows))
	for i, r := range md.picks.rows {
		targets[i] = kittui.Target{Rect: kittui.Rect{Y: md.bodyAt + r.top, Width: width, Height: 1}, Zone: kittui.ZoneRows, Item: pickItem + strconv.Itoa(i)}
	}
	return targets
}

// sheetTargets are what takes a click while a sheet is open: its actions and the help in the action bar, the toast, and
// its scroll bar and the headings of its entries in room.
func (m *Model) sheetTargets(frame []kittui.Target, room kittui.Rect) []kittui.Target {
	md := m.modal
	takes := []kittui.ActionID{actHelp, actHelpF9, kittui.ActionActions, kittui.ActionActionsF4}
	for _, h := range md.hints() {
		takes = append(takes, h.Action)
	}
	var targets []kittui.Target
	for _, t := range frame {
		if t.Item == kittui.ItemToast || slices.Contains(takes, t.Action) {
			targets = append(targets, t)
		}
	}
	if md.sheet() {
		// Under a question the parts are those of the page beneath.
		parts, _ := m.partTargets(room)
		targets = append(targets, parts...)
	}
	return targets
}
