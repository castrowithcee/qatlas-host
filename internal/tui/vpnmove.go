package tui

import (
	"bytes"
	"errors"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// The moving of the hub in the tab VPN: the old hub writes a package that a password opens, the new host imports it and
// becomes the hub with the same key and members, so that no member and no device changes. The password and the package
// reach the root actions only as secret input; the package that the export makes arrives through the captured standard
// error, goes to its file and nowhere else, and neither it nor the password appears in any text of the interface. Agents
// have no part in it: no proposal and no tool offers it.

const (
	formVPNMoveExport formKind = 952
	formVPNMoveImport formKind = 953

	fieldVPNMoveFile = "movefile"
)

// Keys of the tab: move the hub away from this host, import a package, check the DNS name of the hub.
const (
	actVPNMove   kittui.ActionID = "vpnmove"
	actVPNImport kittui.ActionID = "vpnimport"
	actVPNDNS    kittui.ActionID = "vpndns"
)

func vpnMoveKeys() []kittui.Action {
	return []kittui.Action{act(actVPNMove, kittui.LevelLetter, textKeyVPNMove, "M"), act(actVPNImport, kittui.LevelLetter, textKeyVPNImport, "I"),
		act(actVPNDNS, kittui.LevelLetter, textKeyVPNDNS, "N")}
}

// vpnMoveAction runs the keys of the moving; handled is false for a key it has no action for.
func (m *Model) vpnMoveAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	st := m.ts.vpn.st
	switch {
	case id == actVPNMove && st.hub != nil:
		return m.openForm(m.vpnMoveExportForm()), true
	case id == actVPNImport && st.hub == nil && st.membership == nil:
		return m.openForm(m.vpnMoveImportForm()), true
	case id == actVPNDNS && st.hub != nil:
		return m.checkVPNDNS(st.hub.DNSName), true
	}
	return nil, false
}

func (m *Model) vpnMoveExportForm() *settingsForm {
	f := m.newSettingsForm(formVPNMoveExport, textTitleVPNMoveExport, []kittui.FormField{
		textField(fieldVPNMoveFile, textFieldVPNMoveFile, textHintVPNMoveExportFile, ""),
		maskedField(fieldUserFirst, textFieldVPNMovePassword, textHintVPNMovePassword),
		maskedField(fieldUserRepeat, textFieldVPNMoveRepeat, textHintVPNMoveRepeat),
	})
	if f != nil {
		f.form.SetLead(textLeadVPNMoveExport)
	}
	return f
}

func (m *Model) vpnMoveImportForm() *settingsForm {
	f := m.newSettingsForm(formVPNMoveImport, textTitleVPNMoveImport, []kittui.FormField{
		textField(fieldVPNMoveFile, textFieldVPNMoveFile, textHintVPNMoveImportFile, ""),
		maskedField(fieldUserFirst, textFieldVPNMoveOpen, textHintVPNMoveOpen),
	})
	if f != nil {
		f.form.SetLead(textLeadVPNMoveImport)
	}
	return f
}

// submitVPNMove submits the two forms of the moving.
func (m *Model) submitVPNMove(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	if f.kind == formVPNMoveImport {
		return m.submitVPNMoveImport(f, v)
	}
	return m.submitVPNMoveExport(f, v)
}

// submitVPNMoveExport checks the file and the password pair the way the command does, each problem at its field, then
// asks for the export. The package comes back through the captured standard error and goes to the file.
func (m *Model) submitVPNMoveExport(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t, path := m.text, strings.TrimSpace(v[fieldVPNMoveFile].Text)
	err := vpnhub.CheckConfigPath(path)
	if path == "" {
		err = errors.New(t.Lookup(textProblemVPNMoveNoFile))
	}
	if err != nil {
		f.problems(kittui.FormProblem{Field: fieldVPNMoveFile, Cause: err.Error(), NextStep: t.Lookup(textFormFix)})
		return nil
	}
	first, repeat := v[fieldUserFirst].Text, v[fieldUserRepeat].Text
	if ps := m.secretProblems(first, repeat); len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	if len(first) < vpnhub.MinMovePassword {
		f.problems(m.bad(fieldUserFirst, textProblemVPNMoveShort, vpnhub.MinMovePassword))
		return nil
	}
	ask := hostAsk{id: hostchange.ActionVPNHubExport, secret: []byte(first), capture: &bytes.Buffer{},
		question: t.Lookup(textAskVPNMoveExport, kittui.Escape(path)), then: func(bool) tea.Cmd { return m.readVPN() }}
	ask.shown = func(out []byte) bool { return m.showMovePackage(path, out) }
	if m.askHost(ask, f) {
		m.dropForm()
	}
	return nil
}

// showMovePackage writes the package to its file, a new file of the admin with mode 0600, and says what to do next. It
// says whether the output was a package; nothing else is shown from it.
func (m *Model) showMovePackage(path string, out []byte) bool {
	pkg := bytes.TrimSpace(out)
	if !bytes.HasPrefix(pkg, []byte(vpnhub.MovePrefix)) {
		return false
	}
	t := m.text
	uid, gid := 0, 0
	if m.euid() == 0 {
		uid, gid = vpnhub.SudoOwner()
	}
	if err := vpnhub.WriteConfigFile(path, out, uid, gid); err != nil {
		m.hostNotice(t.Lookup(textVPNMoveNotWritten, kittui.Escape(path)),
			[]kittui.DialogLine{{Text: t.Lookup(textVPNMoveNotWrittenWhy, kittui.Escape(err.Error())), Style: kittui.StyleWarn}})
		return true
	}
	m.hostNotice(t.Lookup(textVPNMoveWritten, kittui.Escape(path)), []kittui.DialogLine{
		{Text: t.Lookup(textVPNMoveHolds), Style: kittui.StyleText}, {},
		{Text: t.Lookup(textVPNMoveKeepApart), Style: kittui.StyleWarn}, {},
		{Text: t.Lookup(textVPNMoveNext), Style: kittui.StyleHint}})
	return true
}

// submitVPNMoveImport reads the package and opens it with the password before anything is asked, so that every problem
// stands at its field and the question can name what the package holds. The password and the package go only to the
// secret input of the root action.
func (m *Model) submitVPNMoveImport(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t, path := m.text, strings.TrimSpace(v[fieldVPNMoveFile].Text)
	problem := func(field string, err error) tea.Cmd {
		f.problems(kittui.FormProblem{Field: kittui.FieldID(field), Cause: err.Error(), NextStep: t.Lookup(textFormFix)})
		return nil
	}
	if path == "" {
		return problem(fieldVPNMoveFile, errors.New(t.Lookup(textProblemVPNMoveNoFile)))
	}
	pkg, err := vpnhub.ReadMoveFile(path)
	if err != nil {
		return problem(fieldVPNMoveFile, err)
	}
	pw := []byte(v[fieldUserFirst].Text)
	defer clear(pw)
	mv, err := vpnhub.OpenMove(pkg, pw)
	if err != nil {
		if errors.Is(err, vpnhub.ErrWrongPassword) {
			return problem(fieldUserFirst, err)
		}
		return problem(fieldVPNMoveFile, err)
	}
	secret, err := hostchange.MoveSecret(pkg, pw)
	if err != nil {
		return problem(fieldVPNMoveFile, err)
	}
	hosts, devices, internet := mv.Counts()
	counts := []any{kittui.Escape(mv.DNSName), mv.Network, strconv.Itoa(mv.Port), hosts, devices, internet}
	name := mv.DNSName
	setup := hostAsk{id: hostchange.ActionVPNHubImport, args: hostchange.MoveArgs(mv), secret: secret,
		mask: [][]byte{[]byte(mv.PrivateKey), append([]byte(nil), pw...)}, question: t.Lookup(textAskVPNMoveImport, counts...),
		then: func(applied bool) tea.Cmd {
			if applied {
				return tea.Batch(m.readVPN(), m.checkVPNDNS(name))
			}
			return m.readVPN()
		}}
	return m.askWithWireGuard(f, setup, t.Lookup(textAskVPNMoveImportWG, counts...))
}
