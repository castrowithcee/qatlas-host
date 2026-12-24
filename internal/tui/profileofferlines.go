package tui

import (
	"fmt"
	"slices"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/host/profileoffer"
)

// What the approval of a proposed profile shows. Texts of the profile, the control station and the host are foreign; every
// line of a sheet escapes them.

// offerLines are the whole sheet. The places of the changes go to picks, which is nil without a change.
func (m *Model) offerLines(o *profileOffer, picks *sheetPicks, width int) []string {
	t, p := m.text, o.shown
	lines := []string{""}
	if o.again {
		lines = append(m.wrapped(detailMargin, kittui.StyleWarn, m.styles.Glyph(kittui.GlyphWarning)+" "+t.Lookup(textOfferChanged), width), "")
	}
	lines = append(lines, m.reasonLines(o.info.Reason, width)...)
	if p.Rest() {
		lines = append(lines, append(m.wrapped(detailMargin, kittui.StyleWarn, t.Lookup(textOfferRest, p.Station), width), "")...)
	}
	lines = append(lines, m.offeredText(p.Layer, p.Profile, width)...)
	if !p.Rest() {
		lines = append(append(lines, ""), m.replacedLines(p, width)...)
	}
	lines = append(append(lines, ""), m.wantedLines(p, width)...)
	if !p.Rest() {
		lines = append(lines, "", m.heading(textOfferAssign, width))
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, p.Assign.Sentence, width)...)
		lines = append(lines, m.offerCommands(p.Assign, width)...)
	}
	lines = append(lines, "", m.heading(textOfferChanges, width))
	if picks == nil {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textOfferNoChange), width)...)
	} else {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textOfferLeaveOut), width)...)
		lines = append(lines, m.styledLines(o.over, width)...)
		picks.rows = picks.rows[:0]
		for i, c := range p.Changes {
			lines = append(lines, "")
			entry := m.offeredChange(o, i, c, i == picks.at, width)
			picks.rows = append(picks.rows, pickRow{top: len(lines), height: len(entry)})
			lines = append(lines, entry...)
		}
	}
	lines = append(lines, m.openLines(p, width)...)
	return append(append(lines, ""), m.commandLines(o.args(), width)...)
}

// styledLines are the lines of a question at the indent of a sheet.
func (m *Model) styledLines(of []kittui.DialogLine, width int) []string {
	var lines []string
	for _, l := range of {
		lines = append(lines, m.wrapped(detailIndent, l.Style, l.Prefix+l.Text, width)...)
	}
	return lines
}

// replacedLines say what the layer has now and how that differs from the proposed profile.
func (m *Model) replacedLines(p profileoffer.Preview, width int) []string {
	t, label := m.text, m.layerLabel(p.Layer)
	lines := []string{m.heading(textOfferReplaces, width)}
	r := p.Replaces
	if r == nil {
		return append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textOfferReplacesNone, label), width)...)
	}
	from := t.Lookup(textOfferFromHand)
	switch {
	case r.Station != "":
		from = t.Lookup(textOriginStation, kittui.Escape(r.Station)) + "."
	case r.Path != "":
		from = t.Lookup(textOfferFromSource, kittui.Escape(r.Path), kittui.Escape(short(r.Commit)))
	}
	lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textOfferReplacesOne, label)+" "+from, width)...)
	if len(r.Diff) == 0 {
		return append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textTakeSame, label), width)...)
	}
	return append(lines, m.diffLines(r.Diff, width)...)
}

// diffLines are the lines of profile.Diff in the colour of what goes and what comes.
func (m *Model) diffLines(diff []string, width int) []string {
	var lines []string
	for _, l := range diff {
		style := kittui.StyleHint
		switch {
		case strings.HasPrefix(l, "+"):
			style = kittui.StyleOK
		case strings.HasPrefix(l, "-"):
			style = kittui.StyleFail
		}
		lines = append(lines, m.wrapped(detailIndent, style, l, width)...)
	}
	return lines
}

// wantedLines are the wanted state of the host with the profile, each building block compared with the host as it is.
func (m *Model) wantedLines(p profileoffer.Preview, width int) []string {
	lines := []string{m.heading(textOfferWanted, width)}
	for _, b := range p.Blocks {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, m.text.Lookup(textProfileBlock, b.Name, m.layerLabel(b.Layer), profileValue(b.Value)), width)...)
		d := control.ProfileDrift{Block: b.Name, Layer: string(b.Layer), Status: string(b.Status), Message: b.Message}
		for _, c := range p.Changes {
			if c.Block == b.Name {
				d.Steps = append(d.Steps, offerStep(c.Step))
			}
		}
		lines = append(lines, m.comparedLines(d, width)...)
	}
	return lines
}

func offerStep(s profile.Step) control.ProfileStep {
	return control.ProfileStep{Action: s.Action, Args: s.Args, Keys: s.Keys, Password: s.Password, Port: (*control.ProfilePort)(s.Port)}
}

// offerNotes is the change as a question of the Profiles page, for the notes and the deadline that belong to it.
func (m *Model) offerNotes(c profileoffer.Change) hostAsk {
	step := offerStep(c.Step)
	a := hostAsk{lead: m.stepLead(step)}
	m.sshStep(step, &a)
	m.firewallStep(step, &a)
	return a
}

// offeredChange is one change: its heading with the tick, what becomes of it, whether it gives access, and its commands.
func (m *Model) offeredChange(o *profileOffer, i int, c profileoffer.Change, marked bool, width int) []string {
	t, state := m.text, o.states()[i]
	tick := map[profileoffer.State]string{profileoffer.Runs: "[x]", profileoffer.LeftOut: "[ ]", profileoffer.Waits: "[-]"}[state]
	head, style := "  ", kittui.StyleText
	if marked {
		head, style = m.styles.Glyph(kittui.GlyphCollapsed)+" ", kittui.StyleActiveRow
	}
	head += fmt.Sprintf("%s %s", tick, t.Lookup(textOfferChange, c.Number, len(o.shown.Changes), c.Block, c.Action))
	lines := []string{m.line(detailMargin, style, head, width)}
	add := func(style kittui.TextStyle, text string) {
		lines = append(lines, m.wrapped(detailIndent+2, style, text, width)...)
	}
	switch state {
	case profileoffer.LeftOut:
		add(kittui.StyleWarn, t.Lookup(textOfferLeftOut))
	case profileoffer.Waits:
		add(kittui.StyleWarn, t.Lookup(textOfferWaits))
	}
	if c.Access {
		add(kittui.StyleFail, m.styles.Glyph(kittui.GlyphWarning)+" "+t.Lookup(textOfferAccess))
	}
	add(kittui.StyleText, c.Sentence)
	for _, l := range m.offerNotes(c).lead {
		add(l.Style, l.Prefix+l.Text)
	}
	if c.Password {
		add(kittui.StyleHint, t.Lookup(textOfferPassword))
	}
	if c.NotReversible != "" {
		add(kittui.StyleWarn, t.Lookup(textHostDoneFinal))
	}
	return append(lines, m.offerCommands(c, width)...)
}

func (m *Model) offerCommands(c profileoffer.Change, width int) []string {
	var lines []string
	for _, command := range c.Commands {
		lines = append(lines, m.wrapped(detailIndent+2, kittui.StyleHint, "$ "+command, width)...)
	}
	return lines
}

// openLines are the differences that no change fixes; none is no section.
func (m *Model) openLines(p profileoffer.Preview, width int) []string {
	if len(p.Open) == 0 {
		return nil
	}
	lines := []string{"", m.heading(textOfferOpen, width)}
	for _, o := range p.Open {
		text := m.differs(o.Block, o.Message)
		if o.Block == "firewall" {
			differs, notes := m.firewallDrift(o.Message)
			text = strings.Join(slices.DeleteFunc([]string{differs, notes}, func(s string) bool { return s == "" }), ". ")
		}
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, kittui.Escape(o.Block)+": "+text, width)...)
	}
	return lines
}
