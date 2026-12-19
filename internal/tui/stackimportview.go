package tui

import (
	"fmt"
	"strings"
	"time"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stackimport"
)

// The preview of an import, in the order of 'qhost stack import': what stands against it, what the stack may do on this
// host, then what comes with it. Everything in it comes from the archive, which anyone can make, so every text of it is
// escaped by the helpers that draw it.

// importLines are the whole preview.
func (m *Model) importLines(p stackimport.Preview, width int) []string {
	t := m.text
	still := textImportStill
	if !p.Stopped {
		still = textImportRunning
	}
	text := func(style kittui.TextStyle, s string) []string { return m.wrapped(detailIndent, style, s, width) }
	lines := append([]string{""}, text(kittui.StyleText, t.Lookup(textImportInto, p.Stack, p.Folder))...)
	lines = append(lines, m.importEngineLines(p, width)...)
	lines = append(lines, m.importSourceLines(p, width)...)
	lines = append(lines, text(kittui.StyleText, t.Lookup(textImportArchive, p.File, humanSize(p.Size), p.Created.UTC().Format(time.RFC3339), p.Version, p.Architecture))...)
	lines = append(lines, text(kittui.StyleHint, t.Lookup(still))...)
	lines = append(lines, text(kittui.StyleHint, t.Lookup(textImportSHA, p.SHA256))...)
	if !p.HostChecked {
		no := textImportNoService
		if p.Into.Path != "" {
			no = textImportIntoNoService
		}
		lines = append(lines, text(kittui.StyleWarn, t.Lookup(no))...)
	}
	lines = append(lines, m.importBlockLines(p, width)...)
	lines = append(lines, m.importRightsLines(p, width)...)
	lines = append(lines, m.importNoteLines(p, width)...)
	lines = append(lines, m.importWithLines(p, width)...)
	lines = append(lines, m.importOldHostLines(p, width)...)
	return append(lines, m.importSetupLines(p, width)...)
}

// importBlockLines are what stands against the import: the blocks with what to do, and the parts that could not be
// checked and stop it. A code this version does not know shows the words of the service.
func (m *Model) importBlockLines(p stackimport.Preview, width int) []string {
	t := m.text
	var blockers []control.StackMoveUnchecked
	for _, n := range p.NotChecked {
		if n.Blocker {
			blockers = append(blockers, n)
		}
	}
	if len(p.Blocks)+len(blockers) == 0 {
		return nil
	}
	lines := []string{"", m.line(detailMargin, kittui.StyleFail, t.Lookup(textHeadImportBlocks, len(p.Blocks)+len(blockers)), width)}
	lines = append(lines, m.importIssueLines(p.Blocks, kittui.StyleFail, width)...)
	for _, n := range blockers {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textImportBlockUnchecked, n.What, n.Reason), width)...)
	}
	return lines
}

// importIssueLines are blocks or notes: what it is, what to do and what it concerns. A code this version does not know
// shows the words of the service.
func (m *Model) importIssueLines(list []control.StackMoveIssue, style kittui.TextStyle, width int) []string {
	t := m.text
	var lines []string
	for _, i := range list {
		reason, fix := i.Reason, i.Fix
		if _, known := importIssueTexts[i.Code]; known {
			reason, fix = t.Lookup(importIssueID(i.Code, "reason")), t.Lookup(importIssueID(i.Code, "fix"))
		}
		lines = append(lines, m.wrapped(detailIndent, style, reason, width)...)
		if importDetailCodes[i.Code] {
			lines = append(lines, m.wrapped(detailIndent+2, kittui.StyleHint, t.Lookup(textImportDetail, i.Reason), width)...)
		}
		lines = append(lines, m.wrapped(detailIndent+2, kittui.StyleText, t.Lookup(textMcFix, fix), width)...)
		if len(i.Items) > 0 {
			lines = append(lines, m.wrapped(detailIndent+2, kittui.StyleHint, t.Lookup(textMcItems, strings.Join(i.Items, ", ")), width)...)
		}
	}
	return lines
}

// importEngineLines name a rootless engine the stack goes into and the ranges its owners move between.
func (m *Model) importEngineLines(p stackimport.Preview, width int) []string {
	if !p.Rootless() {
		return nil
	}
	t := m.text
	lines := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textImportEngine, kittui.Escape(p.Engine)), width)
	if o := p.Owners; o != nil {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textImportOwners, o.From.UID.Arg(), o.From.GID.Arg(), o.To.UID.Arg(), o.To.GID.Arg()), width)...)
	}
	return lines
}

// importSourceLines say where the folder goes: a source of its own, or a commit in a source that exists, and whether
// the commit is pushed.
func (m *Model) importSourceLines(p stackimport.Preview, width int) []string {
	t, into := m.text, p.Into
	id, args := textImportSourceOwn, []any{}
	switch {
	case into.Path == "":
	case !p.HostChecked:
		id, args = textImportSourceJoins, []any{into.Path}
	case into.Remote:
		id, args = textImportSourcePush, []any{into.Path, into.URL}
	default:
		id, args = textImportSourceNoPush, []any{into.Path}
	}
	return m.wrapped(detailIndent, kittui.StyleText, t.Lookup(id, args...), width)
}

// importNoteLines are what is worth knowing of the source the folder goes into.
func (m *Model) importNoteLines(p stackimport.Preview, width int) []string {
	if len(p.Notes) == 0 {
		return nil
	}
	lines := []string{"", m.line(detailMargin, kittui.StyleActive, m.text.Lookup(textHeadImportSource, len(p.Notes)), width)}
	return append(lines, m.importIssueLines(p.Notes, kittui.StyleWarn, width)...)
}

// importRow is a line of the preview before it is drawn: a text with its arguments in a style.
type importRow struct {
	style kittui.TextStyle
	id    kittui.TextID
	args  []any
}

// importRightsLines are what the stack may do on this host, in the warning colour and with a word that says so too.
func (m *Model) importRightsLines(p stackimport.Preview, width int) []string {
	t := m.text
	lines := []string{"", m.line(detailMargin, kittui.StyleWarn, t.Lookup(textHeadImportRights), width)}
	lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textImportRightsNote), width)...)
	rows := append(importHostRows(p), importSettingRows(p)...)
	if len(rows) == 0 {
		rows = []importRow{{kittui.StyleHint, textImportNoRights, nil}}
	}
	for _, r := range rows {
		lines = append(lines, m.wrapped(detailIndent, r.style, t.Lookup(r.id, r.args...), width)...)
	}
	return lines
}

func fullRight(key string) bool { return key == "privileged" || key == "use_api_socket" }

// importHostRows are the rights that give the stack full control over the host, and the folders it mounts.
func importHostRows(p stackimport.Preview) []importRow {
	var rows []importRow
	for _, r := range p.Rights {
		if fullRight(r.Key) {
			rows = append(rows, importRow{kittui.StyleFail, textImportFullRight, []any{r.Service, r.Key, r.Value}})
		}
	}
	for _, mt := range p.Mounts {
		row := importRow{kittui.StyleWarn, textImportMount, []any{mt.Service, mt.Path}}
		switch {
		case mt.Socket:
			row.style, row.id = kittui.StyleFail, textImportMountSocket
		case mt.ReadOnly:
			row.id = textImportMountRO
		}
		rows = append(rows, row)
		if mt.Target != "" {
			rows = append(rows, importRow{kittui.StyleHint, textImportMountTarget, []any{mt.Target}})
		}
	}
	return rows
}

// importSettingRows are the commands the settings run, the other rights, the files outside the folder and the builds.
func importSettingRows(p stackimport.Preview) []importRow {
	var rows []importRow
	for _, c := range p.Commands {
		words := make([]string, len(c.Words))
		for i, w := range c.Words {
			words[i] = fmt.Sprintf("%q", w)
		}
		rows = append(rows, importRow{kittui.StyleWarn, textImportCommand, []any{c.Setting, strings.Join(words, " ")}})
	}
	for _, r := range p.Rights {
		if !fullRight(r.Key) {
			rows = append(rows, importRow{kittui.StyleWarn, textImportRight, []any{r.Service, r.Key, r.Value}})
		}
	}
	for _, f := range p.OutsideFiles {
		rows = append(rows, importRow{kittui.StyleWarn, textImportOutside, []any{f}})
	}
	for _, s := range p.Builds {
		rows = append(rows, importRow{kittui.StyleWarn, textImportBuild, []any{s}})
	}
	return rows
}

// importWithLines are what comes with the stack: images, data and dumps.
func (m *Model) importWithLines(p stackimport.Preview, width int) []string {
	t := m.text
	var lines []string
	head := func(id kittui.TextID, n int) {
		heading := t.Lookup(id)
		if n >= 0 {
			heading = t.Lookup(id, n)
		}
		lines = append(lines, "", m.line(detailMargin, kittui.StyleActive, heading, width))
	}
	add := func(style kittui.TextStyle, id kittui.TextID, args ...any) {
		lines = append(lines, m.wrapped(detailIndent, style, t.Lookup(id, args...), width)...)
	}
	if len(p.Images) > 0 {
		head(textHeadImportImages, len(p.Images))
		for _, i := range p.Images {
			style := kittui.StyleText
			state, known := importImageStates[i.State]
			if i.State == control.ImageOther {
				style = kittui.StyleWarn
			}
			if !known {
				state = textImportImageUnknown
			}
			add(style, textImportImage, i.Image, t.Lookup(state))
			if i.Reason != "" {
				add(kittui.StyleHint, textImportDetail, i.Reason)
			}
		}
	}
	head(textHeadImportData, -1)
	add(kittui.StyleText, textImportBytes, humanSize(p.Bytes))
	for _, f := range p.Folders {
		add(kittui.StyleText, textImportFolderData, f)
	}
	for _, v := range p.Volumes {
		id := textImportVolume
		if v.Missing {
			id = textImportVolumeEmpty
		}
		add(kittui.StyleText, id, v.Name)
	}
	if len(p.Omitted) > 0 {
		add(kittui.StyleHint, textImportOmitted, strings.Join(p.Omitted, ", "))
	}
	if len(p.Dumps) > 0 {
		head(textHeadImportDumps, len(p.Dumps))
		for _, d := range p.Dumps {
			what := strings.TrimSpace(d.Kind + " " + d.Service)
			if d.Load {
				add(kittui.StyleText, textImportDumpLoad, what)
			} else {
				add(kittui.StyleHint, textImportDumpSkip, what, d.Reason)
			}
		}
	}
	return lines
}

// importOldHostLines are the notes of the export and what nobody could check.
func (m *Model) importOldHostLines(p stackimport.Preview, width int) []string {
	t := m.text
	var lines []string
	section := func(style kittui.TextStyle, head kittui.TextID, items []string) {
		if len(items) == 0 {
			return
		}
		lines = append(lines, "", m.line(detailMargin, kittui.StyleActive, t.Lookup(head, len(items)), width))
		for _, s := range items {
			lines = append(lines, m.wrapped(detailIndent, style, s, width)...)
		}
	}
	var notes, unchecked []string
	for _, w := range p.Warnings {
		notes = append(notes, strings.TrimSuffix(w.Reason+": "+strings.Join(w.Items, ", "), ": "))
	}
	for _, n := range p.OldNotChecked {
		notes = append(notes, t.Lookup(textImportOldUnchecked, n.Code, n.Reason))
	}
	for _, n := range p.NotChecked {
		if !n.Blocker {
			unchecked = append(unchecked, m.importUncheckedText(n))
		}
	}
	section(kittui.StyleHint, textHeadImportNotes, notes)
	section(kittui.StyleWarn, textHeadImportUnchecked, unchecked)
	return lines
}

// importUncheckedText says what could not be checked. The ports below the first a user may listen on have words of
// their own, after the number and the list the service's reason carries; any other part shows the words of the service.
func (m *Model) importUncheckedText(n control.StackMoveUnchecked) string {
	t := m.text
	_, after, ok1 := strings.Cut(n.Reason, "ports from ")
	first, _, _ := strings.Cut(after, " ")
	_, ports, ok2 := strings.Cut(n.Reason, "publish these: ")
	if n.What != importUncheckedLowPort || !ok1 || !ok2 {
		return t.Lookup(textImportUnchecked, n.What, n.Reason)
	}
	return t.Lookup(textImportLowPorts, kittui.Escape(first), kittui.Escape(ports))
}
