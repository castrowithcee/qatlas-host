package tui

import (
	"errors"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
)

// Host > Control stations pairs hosts. The invitation runs `sudo qhost control invite` and shows the token it
// prints, once; the pairing runs `sudo qhost control redeem` with the pasted token on standard input. Both go
// through the question with the exact command and y, like every change of the host. The token is a secret: it
// lives in the dialog that shows it and in nothing else, and no log or message quotes it.

// actPair opens the form that pairs this host with another one, on the control stations page.
const actPair kittui.ActionID = "pair"

// actStationRekey opens the question that replaces the key of this host as a control station.
const actStationRekey kittui.ActionID = "rekeystation"

// stationKeys are the actions of the control stations page beyond the standard ones.
func stationKeys() []kittui.Action {
	return []kittui.Action{act(actPair, kittui.LevelLetter, textKeyPair, "p"), act(actStationRekey, kittui.LevelLetter, textKeyStationRekey, "u"),
		act(actStationAccess, kittui.LevelLetter, textKeyStationAccess, "s")}
}

const (
	formStationInvite formKind = formHostACL + 1
	formStationPair   formKind = formStationInvite + 1
)

// The values of the choice that lets the station keep the backup keys of this host.
const (
	keepYes = "yes"
	keepNo  = "no"
)

// defaultInviteExpiry is what the form offers for the life of a token.
const defaultInviteExpiry = "1h"

func (m *Model) openStationInvite() tea.Cmd {
	f := m.newSettingsForm(formStationInvite, textTitleStationInvite, []kittui.FormField{
		textField("id", textFieldStationID, textHintStationID, ""),
		choiceField("role", textFieldStationRole, textHintStationRole,
			[]kittui.Choice{choice(pairtoken.RoleRead, textRoleRead), choice(pairtoken.RolePropose, textRolePropose)}, pairtoken.RoleRead),
		textField("expires", textFieldStationExpires, textHintStationExpires, defaultInviteExpiry),
		textField("address", textFieldStationAddress, textHintStationAddress, ""),
		choiceField("keep", textFieldStationKeep, textHintStationKeep,
			[]kittui.Choice{choice(keepYes, textYes), choice(keepNo, textNo)}, keepYes),
	})
	if f != nil {
		f.form.SetLead(textLeadStationInvite)
	}
	return m.openForm(f)
}

func (m *Model) openStationPair() tea.Cmd {
	f := m.newSettingsForm(formStationPair, textTitleStationPair,
		append([]kittui.FormField{maskedField("token", textFieldStationToken, textHintStationToken)}, relayFields(nil)...))
	if f != nil {
		f.form.SetLead(textLeadStationPair)
	}
	return m.openForm(f)
}

// stationIDTaken reports whether the list read last holds a station with this id.
func (m *Model) stationIDTaken(id string) bool {
	for _, s := range m.sys.stn.items {
		if s.ID == id {
			return true
		}
	}
	return false
}

// submitStationForm submits the form of the invitation or of the pairing, or of a proposal to a coupled host.
func (m *Model) submitStationForm(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	if f.kind == formCtlGroup || f.kind == formCtlGroupRename {
		return m.submitGroupForm(f, v)
	}
	if f.kind == formStationAccess {
		return m.submitStationAccess(v)
	}
	if f.kind == formCtlRoute {
		return m.submitRouteForm(f, v)
	}
	if f.kind >= formCtlUpdates {
		return m.submitCtlForm(f, v)
	}
	if f.kind == formStationPair {
		return m.submitStationPair(f, v)
	}
	return m.submitStationInvite(f, v)
}

func (m *Model) submitStationInvite(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	text := func(id string) string { return strings.TrimSpace(v[kittui.FieldID(id)].Text) }
	id, expires, address := text("id"), text("expires"), text("address")
	role := string(v["role"].Choice)
	var ps []kittui.FormProblem
	switch {
	case id != "" && !control.ValidStationID(id):
		ps = append(ps, m.bad("id", textProblemStationID))
	case id != "" && m.stationIDTaken(id):
		ps = append(ps, m.bad("id", textProblemStationTaken))
	}
	if d, err := time.ParseDuration(expires); err != nil || d <= 0 || d > hostchange.MaxInviteLifetime {
		ps = append(ps, m.bad("expires", textProblemStationExpires))
	}
	if len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	m.dropForm()
	// The values go as --name=value, so that none can be read as another option.
	args := []string{"control", "invite", "--confirm", "--output", "json", "--expires=" + expires}
	shown := m.text.Lookup(textStationIDMade)
	if id != "" {
		args, shown = append(args, "--id="+id), kittui.Escape(id)
	}
	if address != "" {
		args = append(args, "--address="+address)
	}
	if role == pairtoken.RolePropose {
		args = append(args, "--role="+role)
	}
	keep := v["keep"].Choice != keepNo
	args = append(args, "--keep-backup-keys="+strconv.FormatBool(keep))
	keepText := textWhatStationKeepNo
	if keep {
		keepText = textWhatStationKeepYes
	}
	question := m.text.Lookup(textAskStationInvite, shown, m.stationRoleWord(role), expires)
	consequence := m.text.Lookup(textWhatStationInvite, stationKeysFile(role)) + " " + m.text.Lookup(keepText)
	m.askSudo(sudoAsk{title: textTitleHostChange, question: question, consequence: consequence, args: args,
		run: func() tea.Cmd {
			return m.runStationCommand(HostRequest{Args: args}, textStationInviteFailed, func(out []byte) bool { return m.stationInvited(out, question) })
		}})
	return nil
}

func (m *Model) submitStationPair(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	text := strings.TrimSpace(v["token"].Text)
	tok, err := pairtoken.Decode(text)
	flags, relay, only, ps := m.relayFlags(v)
	switch {
	case err != nil:
		ps = append(ps, m.bad("token", textProblemStationToken))
	case tok.Expired(m.now()):
		ps = append(ps, m.bad("token", textProblemStationEnded))
	}
	if len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	m.dropForm()
	t := m.text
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
	m.askSudo(sudoAsk{title: textTitleHostChange, lead: lead, args: args, drop: func() { zeroAll(secret) },
		question:    question,
		consequence: t.Lookup(textWhatStationPair),
		run: func() tea.Cmd {
			return m.runStationCommand(HostRequest{Args: args, Secret: secret}, textStationPairFailed, m.stationPaired)
		}})
	return nil
}

// runStationCommand runs a command of the pairing through sudo. onOut shows what it printed and reports whether
// that was an answer; if not, the failure is shown with the reason and next step qhost gave. What the command
// printed may hold the token, so it is overwritten when read.
func (m *Model) runStationCommand(req HostRequest, failed kittui.TextID, onOut func(out []byte) bool) tea.Cmd {
	return m.runHost(req, func(out []byte, err error) tea.Cmd {
		defer zeroAll(out)
		if !onOut(out) {
			m.stationFailed(failed, out, err)
		}
		return tea.Batch(m.loadSystem(true), m.afterHostChange())
	})
}

// stationInvited shows the token of an applied invitation, or the report of one that was not applied.
func (m *Model) stationInvited(out []byte, question string) bool {
	if report, ok := parseReport(out); ok && report.Result != hostchange.ResultApplied {
		m.hostResult(report, hostAsk{question: question})
		return true
	}
	var v struct {
		Token string `json:"token"`
	}
	if !(sudoRun{out: out}).decode(&v) {
		return false
	}
	tok, err := pairtoken.Decode(v.Token)
	if err != nil {
		return false
	}
	m.showStationToken(v.Token, tok)
	return true
}

// showStationToken shows the token once. The dialog is the only holder: closing it drops it. It fills the
// workspace, as the box of the kit is too narrow for the token, which would break inside it.
func (m *Model) showStationToken(token string, tok pairtoken.Token) {
	t := m.text
	ends := tok.Expires.UTC().Format("2006-01-02 15:04:05")
	details := dialogLines([]string{kittui.Escape(token), "", t.Lookup(textStationTokenOnce),
		t.Lookup(textStationTokenEnds, ends, kittui.Escape(tok.Address), tok.Port), t.Lookup(textStationTokenAdmin)})
	dialog, err := m.newDialog(kittui.DialogSpec{Title: textTitleStationToken, Question: t.Lookup(textStationTokenFor, kittui.Escape(tok.ID)),
		Notice: true, Details: details, Answers: []kittui.Answer{{Action: actNo, Label: textAnswerClose}}, Default: actNo,
		Keys: kittui.DialogKeys{Enter: actEnter}})
	if err != nil {
		m.failure = t.Lookup(kittui.TextError, err.Error())
		return
	}
	m.modal = &modal{kind: modalAsk, screen: titleScreen(textTitleStationToken), dialog: dialog, full: true}
}

// stationPaired shows the result of a redemption.
func (m *Model) stationPaired(out []byte) bool {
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
	if !(sudoRun{out: out}).decode(&v) || (v.Address == "" && v.Name == "") || v.ID == "" {
		return false
	}
	t := m.text
	kept := textStationPairedNoKeep
	if v.KeepsKeys {
		kept = textStationPairedKeep
	}
	paired := t.Lookup(textStationPaired, kittui.Escape(v.Address), v.Port)
	if v.Address == "" {
		paired = t.Lookup(textStationPairedRelay, kittui.Escape(v.Name))
	}
	m.hostNotice(paired, dialogLines([]string{
		t.Lookup(textStationPairedAs, kittui.Escape(v.ID), kittui.Escape(v.Role)),
		t.Lookup(textStationPairedKey, kittui.Escape(v.KeyType), kittui.Escape(v.Fingerprint)),
		t.Lookup(kept), t.Lookup(textStationPairedNote)}))
	return true
}

// stationFailed explains a run that gave no answer with the message and the next step that qhost wrote, which
// are the words of the command line too; anything else is the usual reason of a run through sudo.
func (m *Model) stationFailed(title kittui.TextID, out []byte, err error) {
	msg, next := commandFailureLines(err)
	lines := []kittui.DialogLine{{Text: kittui.Escape(msg), Style: kittui.StyleWarn}}
	if msg == "" {
		lines[0].Text = m.sudoProblem(out, err)
	}
	if next != "" {
		lines = append(lines, kittui.DialogLine{Text: kittui.Escape(next), Style: kittui.StyleHint})
	}
	m.hostNotice(m.text.Lookup(title), lines)
}

// commandFailureLines are the message and the next step of the failure qhost wrote to standard error, "qhost:
// <code>: <message>" and the line below it; empty when there is none.
func commandFailureLines(err error) (msg, next string) {
	var re *hostRunError
	if !errors.As(err, &re) {
		return "", ""
	}
	lines := strings.Split(re.stderr, "\n")
	for i, l := range lines {
		rest, ok := strings.CutPrefix(strings.TrimSpace(ansi.Strip(l)), "qhost: ")
		if !ok || rest == "" {
			continue
		}
		if c, m, found := strings.Cut(rest, ": "); found && isErrorCode(c) {
			rest = m
		}
		if i+1 < len(lines) {
			next = strings.TrimSpace(ansi.Strip(lines[i+1]))
		}
		return rest, next
	}
	return "", ""
}
