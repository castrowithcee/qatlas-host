package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// The lines of the overview of a setup file. A reason is the English text of the check; it names no value of the file
// except the user name, a port or the reason of a port.

var fsEntryStatus = map[firstsetup.EntryStatus]kittui.TextID{
	firstsetup.EntryRuns: textFsEntryRuns, firstsetup.EntryDone: textFsEntryDone, firstsetup.EntryNoFit: textFsEntryNoFit,
	firstsetup.EntryElsewhere: textFsEntryElsewhere, firstsetup.EntrySkipped: textFsEntrySkipped,
}

// fsEntryWays say where to catch up an entry that is not part of the setup.
var fsEntryWays = map[string]kittui.TextID{"firewall": textFsWayFirewall, "recipes": textFsWayRecipes}

// fsRequiredRows name the required steps, which the page itself asks for again.
var fsRequiredRows = map[firstsetup.Step]kittui.TextID{
	firstsetup.StepAdmin: textFsRowAdmin, firstsetup.StepHarden: textFsRowHarden, firstsetup.StepRoot: textFsRowRoot,
}

// fsOverviewLead are the lines of the overview: the entries, the password, the changes with their commands, the areas,
// what follows in another login and what stays open.
func (m *Model) fsOverviewLead(plan firstsetup.FilePlan, acts []firstsetup.Action, run fsFileRun, password []byte, random bool) []kittui.DialogLine {
	t := m.text
	lead := m.fsEntryLines(plan)
	if len(acts) > 0 && acts[0].ID == hostchange.ActionUserCreate {
		lead = append(lead, kittui.DialogLine{Text: t.Lookup(textFsMustChange, acts[0].Args[0])})
		if random {
			lead = append(lead, kittui.DialogLine{Text: t.Lookup(textFsPassword, acts[0].Args[0], string(password)), Style: kittui.StyleWarn})
		}
	}
	if len(run.asks) > 0 {
		lead = append(append(lead, kittui.DialogLine{}, kittui.DialogLine{Text: t.Lookup(textFsFileChanges)}), run.lines...)
	}
	if len(run.areas) > 0 {
		lead = append(lead, kittui.DialogLine{}, kittui.DialogLine{Text: t.Lookup(textFsFileAreas)})
		for _, c := range run.areas {
			id := textFsAreaShow
			if !c.on {
				id = textFsAreaHide
			}
			lead = append(lead, kittui.DialogLine{Text: t.Lookup(id, t.Lookup(fsAreaLabel(c.area)))})
		}
	}
	if plan.Wait != firstsetup.WaitNone || len(acts) < len(plan.Actions) {
		lead = append(lead, kittui.DialogLine{}, kittui.DialogLine{Text: m.fsWording(textFsFileLater, textFsProfileLater), Style: kittui.StyleWarn})
	}
	if open := m.fsOpenTexts(plan.Open); len(open) > 0 {
		lead = append(lead, kittui.DialogLine{})
		for _, l := range open {
			lead = append(lead, kittui.DialogLine{Text: l})
		}
	}
	return lead
}

// fsEntryLines are the entries of the file, each with what the setup does with it, and the note on a password.
func (m *Model) fsEntryLines(plan firstsetup.FilePlan) []kittui.DialogLine {
	t := m.text
	lines := []kittui.DialogLine{{Text: m.fsWording(textFsFileEntries, textFsProfileEntries)}}
	for _, e := range plan.Entries {
		text := t.Lookup(textFsFileEntry, e.Name, t.Lookup(fsEntryStatus[e.Status]))
		if e.Reason != "" {
			text += " (" + e.Reason + ")"
		}
		if id, ok := fsEntryWays[e.Name]; ok && e.Way != "" {
			text += " " + t.Lookup(textFsFileWay, t.Lookup(id))
		}
		style := kittui.StyleText
		if e.Status == firstsetup.EntryNoFit {
			style = kittui.StyleWarn
		}
		lines = append(lines, kittui.DialogLine{Text: text, Style: style})
	}
	if plan.HasPassword {
		lines = append(lines, kittui.DialogLine{Text: t.Lookup(textFsFileHasPassword), Style: kittui.StyleWarn})
	}
	return lines
}

// fsOpenTexts are the heading and one line per point the file leaves open, with the way to it; nil when none is.
func (m *Model) fsOpenTexts(open []firstsetup.OpenPoint) []string {
	if len(open) == 0 {
		return nil
	}
	out := []string{m.fsWording(textFsFileStillOpen, textFsProfileStillOpen)}
	for _, o := range open {
		line := "- " + m.fsOpenWay(o)
		if o.Reason != "" {
			line += " (" + o.Reason + ")"
		}
		out = append(out, line)
	}
	return out
}

// fsOpenWay names an open point with the way to it in the language of the interface.
func (m *Model) fsOpenWay(o firstsetup.OpenPoint) string {
	t := m.text
	if id, ok := fsOpenWays[o.Step]; ok {
		return t.Lookup(id)
	}
	if id, ok := fsRequiredRows[o.Step]; ok {
		return t.Lookup(textFsWaySetup, t.Lookup(id))
	}
	if id, ok := fsEntryWays[o.Entry]; ok {
		return t.Lookup(id)
	}
	return t.Lookup(textFsFileEntryName, o.Entry)
}
