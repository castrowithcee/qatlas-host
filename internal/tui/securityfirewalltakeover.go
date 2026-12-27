package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// Where another tool leads the firewall (nftables, iptables or Plesk), the Firewall page shows its rules next to the
// ufw rules they become and, when every rule can be mapped, n takes it over in two questions: the first sets ufw up
// next to the other firewall, the second turns the other off. Both ask for a deadline, so the root helper takes the
// step back unless a new login confirms it. A rule that cannot be mapped stops the takeover and is named.

// takeoverRevertAfter is the time to log in anew and confirm a step of the takeover.
const takeoverRevertAfter = "10m"

// readTakeoverSystem reads the takeover in this process, which has root, for the report read.
func readTakeoverSystem(ctx context.Context, r firewall.Report) *hostfirewall.Takeover {
	t, ok := firewall.TakeoverFor(ctx, firewall.SystemEnv(), r)
	if !ok {
		return nil
	}
	return &t
}

// takeoverOffered says n has a takeover to start: the rules were read as root and every one of them can be mapped.
func (m *Model) takeoverOffered() bool {
	t := m.sec.fw.take
	return m.sec.page == secFirewall && t != nil && t.Ready()
}

func (m *Model) kindLabel(kind string) string { return m.text.Lookup(textFwKind + kittui.TextID(kind)) }

// takeoverLines is the section of the page that sets the rules of the other firewall next to those of ufw.
func (m *Model) takeoverLines(width int) []string {
	tk, t := m.sec.fw.take, m.text
	if tk == nil {
		return nil
	}
	// A rule that stops the takeover says so itself.
	state := ""
	if tk.Ready() {
		state = t.Lookup(textFwTakeReady)
	}
	// The rules that stop the takeover come first: they are why it does not go ahead.
	var unclear, rest []hostfirewall.TakeoverRule
	for _, r := range tk.Rules {
		if r.Unclear != "" {
			unclear = append(unclear, r)
		} else {
			rest = append(rest, r)
		}
	}
	lines := m.framed(t.Lookup(textFwTakeover), state, width, 0, func(w int) []string {
		var out []string
		for _, r := range append(unclear, rest...) {
			out = append(out, m.takeoverRule(r, w)...)
		}
		return out
	})
	return lines
}

// takeoverCards say that the firewall of another tool can be taken over, or what stops it.
func (m *Model) takeoverCards() []tuiparts.Card {
	tk, t := m.sec.fw.take, m.text
	if tk == nil {
		return nil
	}
	label := m.kindLabel(tk.Kind)
	if !tk.Ready() {
		text := t.Lookup(textFwTakeAbort)
		for _, p := range tk.Problems {
			text += "\n" + p
		}
		return []tuiparts.Card{{ID: "fw.takeover", Kind: kittui.NoticeWarning, Title: t.Lookup(textCardTakeAbort, label), Text: text}}
	}
	text := t.Lookup(textFwTakeHow, label, label, takeoverRevertAfter)
	if tk.Kind == hostfirewall.TakeoverPlesk {
		text += "\n" + t.Lookup(textFwTakePlesk)
	}
	return []tuiparts.Card{{ID: "fw.takeover", Kind: kittui.NoticeInfo, Title: t.Lookup(textCardTake, label), Text: text, Button: pageButton(actAdd, textKeyFwTakeover)}}
}

// takeoverRule is one rule of the other firewall and what it becomes.
func (m *Model) takeoverRule(r hostfirewall.TakeoverRule, width int) []string {
	t := m.text
	what, st := m.takeoverText(r, r.Note), kittui.StyleHint
	switch {
	case r.Unclear != "":
		what, st = t.Lookup(textFwTakeUnclear, m.takeoverText(r, r.Unclear)), kittui.StyleWarn
	case len(r.UFW) > 0:
		what, st = "ufw "+strings.Join(r.UFW, ", ufw "), kittui.StyleText
	}
	out := m.wrapped(detailIndent, kittui.StyleText, r.Place+" ("+r.Family+"): "+r.Existing, width)
	return append(out, m.wrapped(detailIndent+2, st, "-> "+what, width)...)
}

// takeoverText is the note or reason of a rule in the language of the interface; a code this version does not know
// shows the English text of the report.
func (m *Model) takeoverText(r hostfirewall.TakeoverRule, text string) string {
	if t, ok := m.text.Find(textFwTakeCode + kittui.TextID(r.Code)); ok && r.Code != "" {
		return t
	}
	return text
}

// askTakeoverSetup is n where a takeover is offered: the first of its two questions.
func (m *Model) askTakeoverSetup() tea.Cmd {
	t, tk := m.text, *m.sec.fw.take
	label := m.kindLabel(tk.Kind)
	lead := []kittui.DialogLine{{Text: t.Lookup(textAskFwTakeSetupWhat, label, label)}, {Text: t.Lookup(textAskFwTakeBack, takeoverRevertAfter), Style: kittui.StyleWarn}}
	if tk.Kind == hostfirewall.TakeoverPlesk {
		lead = append(lead, kittui.DialogLine{Text: t.Lookup(textFwTakePlesk), Style: kittui.StyleWarn})
	}
	setup := hostAsk{id: hostchange.ActionFirewallTakeoverSetup, args: tk.SetupArgs(), question: t.Lookup(textAskFwTakeSetup, label),
		revertAfter: takeoverRevertAfter, lead: lead}
	setup.then = func(applied bool) tea.Cmd {
		if !applied {
			return nil
		}
		// ufw leads now, so the page no longer offers the takeover; the second question follows at once and stands alone.
		m.sec.fw.take = nil
		m.askTakeoverOff(tk)
		return m.readRevert()
	}
	m.askHost(setup, nil)
	return nil
}

// askTakeoverOff asks to turn the other firewall off, after the person had the chance to check a new login.
func (m *Model) askTakeoverOff(tk hostfirewall.Takeover) {
	t := m.text
	label := m.kindLabel(tk.Kind)
	args := tk.SetupArgs()[:1]
	if tk.Kind == hostfirewall.TakeoverPlesk {
		args = append(args, hostfirewall.TakeoverPanelWord)
	}
	lead := []kittui.DialogLine{{Text: t.Lookup(textAskFwTakeOffDone, label)}, {Text: t.Lookup(textAskFwTakeOffWhat, label)},
		{Text: t.Lookup(textAskFwTakeBack, takeoverRevertAfter), Style: kittui.StyleWarn}}
	m.askHost(hostAsk{id: hostchange.ActionFirewallTakeoverOff, args: args, question: t.Lookup(textAskFwTakeOff, label, label), danger: true,
		revertAfter: takeoverRevertAfter, lead: lead, then: func(bool) tea.Cmd { return tea.Batch(m.firewallDone(true), m.readRevert()) }}, nil)
}
