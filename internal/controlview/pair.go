package controlview

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// Pairing runs 'qhost control redeem' with the pasted token on standard input, after a question like every change. The
// token is a secret: no log or message quotes it.

// OpenPair opens the form that pairs this station with a host.
func (m *View) OpenPair() tea.Cmd {
	return m.ask(formPair, textTitleStationPair, textLeadStationPair,
		append([]kittui.FormField{tuiparts.MaskedField("token", textFieldStationToken, textHintStationToken)}, relayFields(nil)...))
}

func (m *View) submitPair(v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	text := strings.TrimSpace(v["token"].Text)
	tok, err := pairtoken.Decode(text)
	flags, relay, only, ps := m.relayFlags(v)
	switch {
	case err != nil:
		ps = append(ps, m.bad("token", textProblemStationToken))
	case tok.Expired(m.Now()):
		ps = append(ps, m.bad("token", textProblemStationEnded))
	}
	if len(ps) > 0 {
		m.Problems(ps...)
		return nil
	}
	m.DropForm()
	t := m.Text()
	args := append([]string{"control", "redeem", "--stdin", "--output", "json"}, flags...)
	secret := []byte(text + "\n")
	lead := dialogLines([]string{t.Lookup(textStationPairHost, kittui.Escape(tok.HostKeyType), kittui.Escape(tok.HostKeyFingerprint)),
		t.Lookup(textStationPairEnds, tok.Expires.UTC().Format("2006-01-02 15:04:05"))})
	question := t.Lookup(textAskStationPair, kittui.Escape(tok.Address), tok.Port, kittui.Escape(tok.ID))
	if relay != nil {
		way := kittui.Escape(relay.Person + "/" + relay.Machine + "/" + relay.Service)
		lead = append(lead, dialogLines([]string{t.Lookup(textStationPairRelayNote, way)})...)
		if only {
			question = t.Lookup(textAskStationPairRelay, kittui.Escape(relay.Machine), kittui.Escape(tok.ID))
		}
	}
	m.AskCommand(Question{Title: tuiparts.TextTitleHostChange, Lead: lead, Text: question, Consequence: t.Lookup(textWhatStationPair)},
		Command{Args: args, Secret: secret, Done: m.changed(textStationPairFailed, m.stationPaired)})
	return nil
}

// changed is the end of a pairing or of a new key: shown shows what the command printed and reports whether that was an
// answer; if not, the failure is shown with the reason and next step qhost gave. What it printed is overwritten when read.
func (m *View) changed(failed kittui.TextID, shown func(out []byte) bool) func([]byte, error) tea.Cmd {
	return func(out []byte, err error) tea.Cmd {
		defer clear(out)
		if !shown(out) {
			m.CommandFailed(failed, out, err)
		}
		return m.AfterCommand()
	}
}

// stationPaired shows the result of a redemption.
func (m *View) stationPaired(out []byte) bool {
	var v struct {
		Address     string `json:"address"`
		Port        int    `json:"port"`
		ID          string `json:"id"`
		Role        string `json:"role"`
		KeyType     string `json:"host_key_type"`
		Fingerprint string `json:"host_key_fingerprint"`
		KeepsKeys   bool   `json:"keeps_backup_keys"`
		Name        string `json:"name"`
	}
	if !decode(out, &v) || (v.Address == "" && v.Name == "") || v.ID == "" {
		return false
	}
	t := m.Text()
	kept := textStationPairedNoKeep
	if v.KeepsKeys {
		kept = textStationPairedKeep
	}
	paired := t.Lookup(textStationPaired, kittui.Escape(v.Address), v.Port)
	if v.Address == "" {
		paired = t.Lookup(textStationPairedRelay, kittui.Escape(v.Name))
	}
	m.Notice(paired, dialogLines([]string{
		t.Lookup(textStationPairedAs, kittui.Escape(v.ID), kittui.Escape(v.Role)),
		t.Lookup(textStationPairedKey, kittui.Escape(v.KeyType), kittui.Escape(v.Fingerprint)),
		t.Lookup(kept), t.Lookup(textStationPairedNote)}))
	return true
}

// RoleWord is the role of a station in words; a role this version does not know stands as the host reported it.
func RoleWord(t kittui.Translator, role string) string {
	switch role {
	case control.StationRoleRead:
		return t.Lookup(tuiparts.TextRoleRead)
	case control.StationRolePropose:
		return t.Lookup(tuiparts.TextRolePropose)
	}
	return kittui.Escape(role)
}
