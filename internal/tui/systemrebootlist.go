package tui

import (
	"unicode"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// The packages that ask for the restart of the host. Host > Updates counts them in one line, which a click or p
// opens as a list.

// restartPackages says the page holds packages that ask for a restart.
func (p *updatesPage) restartPackages() bool {
	return p.ov.Reboot.Required && len(p.ov.Reboot.Packages) > 0
}

// rebootNote is the one line about a restart that is due.
func (m *Model) rebootNote(r pkgmgr.Reboot) string {
	switch {
	case len(r.Packages) == 1:
		return m.text.Lookup(textUpdRebootOne)
	case len(r.Packages) > 1:
		return m.text.Lookup(textUpdReboot, len(r.Packages))
	case r.Reason == "kernel":
		return m.text.Lookup(textUpdRebootKernel)
	}
	return m.text.Lookup(textUpdRebootPlain)
}

// restartPart makes the line about the restart at row y of the workspace open the list on a click.
func (m *Model) restartPart(width, y int) {
	m.parts = append(m.parts, mousePart{rect: kittui.Rect{Y: y, Width: width, Height: 1},
		targets: []kittui.Target{{Rect: kittui.Rect{Width: width, Height: 1}, Zone: kittui.ZoneRows, Action: actRebootList}}})
}

// restartListAction is p on the updates page; nil for another key or while no package asks for a restart.
func (m *Model) restartListAction(id kittui.ActionID) func() tea.Cmd {
	if id != actRebootList || m.sys.updatesList() == nil || !m.sys.upd.restartPackages() {
		return nil
	}
	return m.openRestartList
}

func (m *Model) openRestartList() tea.Cmd {
	t, names := m.text, m.sys.upd.ov.Reboot.Packages
	question := t.Lookup(textUpdRebootAsk, len(names))
	if len(names) == 1 {
		question = t.Lookup(textUpdRebootAskOne)
	}
	dialog, err := m.newDialog(kittui.DialogSpec{Title: textTitleRebootList, Question: question,
		Consequence: t.Lookup(textUpdRebootWhy), Details: m.restartLines(names), Notice: true,
		Answers: []kittui.Answer{{Action: actNo, Label: textAnswerClose}}, Default: actNo,
		Keys: dialogScrollKeys()})
	if err != nil {
		m.failure = t.Lookup(kittui.TextError, err.Error())
		return nil
	}
	m.modal = &modal{kind: modalAsk, screen: titleScreen(textTitleRebootList), dialog: dialog}
	return nil
}

// restartLines is a line per package. Packages of one family, the name up to the version in it, such as the
// kernel images, stand together under a line with their count, where the first of them was.
func (m *Model) restartLines(names []string) []kittui.DialogLine {
	var order []string
	groups := map[string][]string{}
	for _, name := range names {
		f := packageFamily(name)
		if groups[f] == nil {
			order = append(order, f)
		}
		groups[f] = append(groups[f], name)
	}
	var lines []kittui.DialogLine
	for _, f := range order {
		members, prefix := groups[f], "- "
		if len(members) > 1 {
			lines = append(lines, kittui.DialogLine{Prefix: prefix, Text: m.text.Lookup(textUpdRebootGroup, f, len(members))})
			prefix = "    "
		}
		for _, name := range members {
			lines = append(lines, kittui.DialogLine{Prefix: prefix, Text: name})
		}
	}
	return lines
}

// packageFamily is the name of a package up to the first part that starts with a digit.
func packageFamily(name string) string {
	for i := 1; i+1 < len(name); i++ {
		if name[i] == '-' && unicode.IsDigit(rune(name[i+1])) {
			return name[:i]
		}
	}
	return name
}
