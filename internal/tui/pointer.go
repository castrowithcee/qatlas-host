package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The tooltips of the click targets of qhost that are no button.
const (
	textTipOpen    kittui.TextID = "tip.open"
	textTipHistory kittui.TextID = "tip.history"
	textTipHeld    kittui.TextID = "tip.held"
)

func tipEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{textTipOpen: "Open this entry", textTipHistory: "Open the setting of the usage history",
		textTipHeld: "Decide about the new stacks that are held back"}
}

func tipGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{textTipOpen: "Diesen Eintrag öffnen", textTipHistory: "Zur Einstellung des Verlaufs",
		textTipHeld: "Über die angehaltenen neuen Stacks entscheiden"}
}

// keyTip gives target the sentence of what a click on it does and the key that does it too.
func (m *Model) keyTip(target kittui.Target, text kittui.TextID, id kittui.ActionID) kittui.Target {
	target.Tip = m.text.Lookup(text)
	if keys := m.pageKeys(); len(keys.Keys(id)) > 0 {
		target.TipKey = keys.KeyNameLabel(keys.Keys(id)[0])
	}
	return target
}

// pointerSeen gives msg to the highlight and the tooltip first; quiet says that nothing else is to read it.
func (m *Model) pointerSeen(msg tea.Msg) (quiet bool, cmd tea.Cmd) {
	m.ptr.Tip.Off = m.tips.Off
	return m.ptr.Update(msg)
}

// View builds the screen again only where the last message was more than a motion of the pointer.
func (m *Model) View() tea.View {
	if !m.ptr.Quiet() {
		screen := m.render()
		m.ptr.Tip.Off = m.tips.Off
		m.ptr.Frame(m.styles, screen, m.shown, m.mouseMap,
			kittui.TooltipSpec{Keys: m.pageKeys(), Input: m.input(), Text: m.text, Width: m.width, Height: m.height})
	}
	v := tea.NewView(m.ptr.Screen())
	v.AltScreen = true
	v.Images = m.ptr.Pictures()
	if m.mouseOn {
		v.MouseMode = m.ptr.Hover.MouseMode()
	}
	return v
}
