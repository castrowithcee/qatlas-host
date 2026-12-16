package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// On the Backups targets page each target says which control stations keep its key, and which would but do not yet.
// What is encrypted for whom stands in the file the host service reads; the recipient of each station comes from the
// list of the control stations.

// actBackupKeepKeys encrypts the keys of the targets for the stations that keep them and have no copy yet.
const actBackupKeepKeys kittui.ActionID = "bkkeepkeys"

func keptKeysKeys() []kittui.Action {
	return []kittui.Action{act(actBackupKeepKeys, kittui.LevelLetter, textKeyBkKeepKeys, "v")}
}

// keptKeysState is the file of the kept keys as read last.
type keptKeysState struct {
	// src reads the file; nil reads nothing, as in tests.
	src  func() (backuptarget.KeptKeys, error)
	keys backuptarget.KeptKeys
	read bool
}

// keptKeysMsg carries a read of the file.
type keptKeysMsg struct {
	keys backuptarget.KeptKeys
	err  error
}

func readKeptKeysSystem() (backuptarget.KeptKeys, error) {
	return backuptarget.ReadKeptKeys(backuptarget.KeptKeysPath)
}

// readKeptKeys reads the file off the event loop.
func (m *Model) readKeptKeys() tea.Cmd {
	src := m.bk.kept.src
	if src == nil {
		return nil
	}
	return func() tea.Msg {
		k, err := src()
		return keptKeysMsg{k, err}
	}
}

// applyTo takes a read; a file that cannot be read leaves the column without a statement.
func (msg keptKeysMsg) applyTo(m *Model) {
	m.bk.kept = keptKeysState{src: m.bk.kept.src, keys: msg.keys, read: msg.err == nil}
	m.fillBackupTargets()
}

// keptKeysOf says for a target which stations keep its key and which would but have no copy; known is false while the
// stations or the file are not read.
func (m *Model) keptKeysOf(target string) (kept, open []string, known bool) {
	p := &m.sys.stn
	if !m.bk.kept.read || !p.read || p.err != nil {
		return nil, nil, false
	}
	for _, s := range p.items {
		switch {
		case s.BackupKeyRecipient == "":
		case m.bk.kept.keys.Targets[target][s.BackupKeyRecipient] != "":
			kept = append(kept, kittui.Escape(s.ID))
		default:
			open = append(open, kittui.Escape(s.ID))
		}
	}
	return kept, open, true
}

// keptKeysCell is the statement of the column of a target.
func (m *Model) keptKeysCell(target string) string {
	t := m.text
	kept, open, known := m.keptKeysOf(target)
	switch {
	case !known:
		return t.Lookup(textNoValue)
	case len(kept) > 0 && len(open) > 0:
		return t.Lookup(textBkKeptSome, strings.Join(kept, ", "), strings.Join(open, ", "))
	case len(kept) > 0:
		return t.Lookup(textBkKept, strings.Join(kept, ", "))
	case len(open) > 0:
		return t.Lookup(textBkKeptOpen, strings.Join(open, ", "))
	}
	return t.Lookup(textBkKeptNone)
}

// keptKeysOpen reports whether a station lacks the copy of a key it should keep.
func (m *Model) keptKeysOpen() bool {
	for name := range m.bk.st.Targets {
		if _, open, _ := m.keptKeysOf(name); len(open) > 0 {
			return true
		}
	}
	return false
}

// keptKeysHint is the sentence above the list when copies are missing, with the way to make them.
func (m *Model) keptKeysHint(width int) []string {
	if !m.keptKeysOpen() {
		return nil
	}
	return append(m.wrapped(detailMargin, kittui.StyleWarn, m.text.Lookup(textBkKeepKeysHint), width), "")
}

// keptKeysHints are the keys of the page that belong to the kept keys.
func (m *Model) keptKeysHints() []kittui.Hint {
	if !m.keptKeysOpen() {
		return nil
	}
	return []kittui.Hint{{Action: actBackupKeepKeys, Label: textKeyBkKeepKeys, Priority: 3}}
}

// askBackupKeepKeys asks to encrypt the keys for the stations that miss them, as root through sudo.
func (m *Model) askBackupKeepKeys() {
	if !m.keptKeysOpen() {
		m.warn(m.text.Lookup(textBkKeepKeysNothing))
		return
	}
	m.askHost(hostAsk{id: hostchange.ActionBackupKeepKeys, question: m.text.Lookup(textAskBkKeepKeys), final: m.text.Lookup(textWhatBkKeepKeys),
		then: func(bool) tea.Cmd { return m.readBackupTargets() }}, nil)
}
