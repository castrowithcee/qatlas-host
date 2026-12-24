package tui

import (
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// A new release of qhost can correct what an older one set up. The list and the view of a recipe say so, and the action
// asks like every other one on a recipe. Without a correction the area shows nothing about it.

const actRecipeCorrect kittui.ActionID = "recipecorrect"

// The texts of the correction of a recipe.
const (
	textRcpCorrection       kittui.TextID = "software.st.correction"
	textRcpAsRoot           kittui.TextID = "software.st.asroot"
	textKeyRcpCorrect       kittui.TextID = "key.rcpcorrect"
	textAskRcpCorrect       kittui.TextID = "ask.rcp.correct"
	textRcpCorrectNote      kittui.TextID = "software.note.correct"
	textRcpCorrectHead      kittui.TextID = "software.correct.head"
	textRcpCorrectRestarts  kittui.TextID = "software.correct.restarts"
	textRcpCorrectStack     kittui.TextID = "software.correct.stack"
	textRcpCorrectUnread    kittui.TextID = "software.correct.unread"
	textRcpCorrectUnreadToo kittui.TextID = "software.correct.unreadtoo"
)

var correctTexts = map[kittui.TextID][2]string{
	textRcpCorrection: {"correction ready", "Korrektur bereit"},
	textRcpAsRoot:     {"check as root", "als root prüfen"},
	textKeyRcpCorrect: {"correct", "korrigieren"},
	textAskRcpCorrect: {"Apply the correction of %s?", "Die Korrektur für %s anwenden?"},
	textRcpCorrectNote: {"Qatlas Host brings the tool to what this release sets up. The stored settings stay as they are.",
		"Qatlas Host bringt das Werkzeug auf den Stand dieses Release. Die gespeicherten Einstellungen bleiben, wie sie sind."},
	textRcpCorrectHead:     {"Correction of this release", "Korrektur dieses Release"},
	textRcpCorrectRestarts: {"Restarts: %s", "Startet neu: %s"},
	textRcpCorrectStack:    {"stack %s", "Stack %s"},
	textRcpCorrectUnread: {"Only root can tell whether this release corrects something here, because only root may read %s. If there is nothing to correct, nothing changes.",
		"Erst root kann prüfen, ob dieses Release hier etwas korrigiert, weil nur root %s lesen darf. Gibt es nichts zu korrigieren, ändert sich nichts."},
	textRcpCorrectUnreadToo: {"Only root can tell whether there is more to correct, because only root may read %s.",
		"Erst root kann prüfen, ob es noch mehr zu korrigieren gibt, weil nur root %s lesen darf."},
}

func correctEnglish() map[kittui.TextID]string { return pickTexts(correctTexts, 0) }
func correctGerman() map[kittui.TextID]string  { return pickTexts(correctTexts, 1) }

func (m *Model) canCorrect(r recipeRow) bool { return r.pending.State() != "" }

// recipeWord is the state of a recipe in the list and on the frame of its view: that there is a correction, which only a
// tool that qhost leads can have, else what the host has of it.
func (m *Model) recipeWord(r recipeRow) string {
	switch r.pending.State() {
	case recipe.CorrectionAvailable:
		return m.text.Lookup(textRcpCorrection)
	case recipe.CorrectionNeedsRoot:
		return m.text.Lookup(textRcpAsRoot)
	}
	return m.recipeStatus(r.det)
}

// correctionLines say what the correction changes, what restarts and what only root can tell.
func (m *Model) correctionLines(p recipe.Pending) []string {
	t := m.text
	var out []string
	for _, c := range p.Changes {
		out = append(out, c.In(string(m.lang)))
	}
	if p.Unread != "" {
		id := textRcpCorrectUnread
		if len(p.Changes) > 0 {
			id = textRcpCorrectUnreadToo
		}
		out = append(out, t.Lookup(id, p.Unread))
	}
	if len(p.Restarts) == 0 {
		return out
	}
	restarts := make([]string, len(p.Restarts))
	for i, r := range p.Restarts {
		if name, stack := strings.CutPrefix(r, "stack "); stack {
			r = t.Lookup(textRcpCorrectStack, name)
		}
		restarts[i] = r
	}
	return append(out, t.Lookup(textRcpCorrectRestarts, strings.Join(restarts, ", ")))
}

// correctionView is the part of the view of a recipe about its correction, empty where there is none.
func (m *Model) correctionView(p recipe.Pending, width int) []string {
	if p.State() == "" {
		return nil
	}
	out := []string{"", m.line(detailIndent, kittui.StyleActive, m.text.Lookup(textRcpCorrectHead), width)}
	for _, l := range m.correctionLines(p) {
		out = append(out, m.wrapped(detailIndent, kittui.StyleText, l, width)...)
	}
	return out
}

// correctionLead are the same lines in the question, below its note.
func (m *Model) correctionLead(p recipe.Pending) []kittui.DialogLine {
	var lead []kittui.DialogLine
	for _, l := range m.correctionLines(p) {
		lead = append(lead, kittui.DialogLine{Prefix: "  ", Text: l})
	}
	return lead
}
