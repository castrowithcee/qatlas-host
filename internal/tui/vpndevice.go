package tui

import (
	"bytes"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
	"github.com/castrowithcee/qatlas-host/internal/qrcode"
)

// The devices of the hub in the tab VPN: a form adds one, its configuration is shown once, and a file can keep it.
// The private key of a device that qhost makes is written by the root step to the standard error of the change. The
// request captures that stream (HostRequest.Capture), so it reaches neither the terminal nor a message nor the reason
// of a failure. showDevice copies the configuration into the one dialog that shows it, and the buffer of the run is
// overwritten when the run is over. Closing the dialog overwrites the copy; no field of the model, no log and no
// history holds it afterwards.

const (
	formVPNDevice formKind = 950

	fieldVPNKey    = "keyway"
	fieldVPNReach  = "reach"
	fieldVPNPubKey = "pubkey"
	deviceKeyMade  = "made"
	deviceKeyOwn   = "own"
	actVPNDevice   = kittui.ActionID("vpndevice")
)

func (m *Model) vpnDeviceForm() *settingsForm {
	reach := []kittui.Choice{choice(hostchange.DeviceReachVPN, textVPNDeviceReachVPN), choice(hostchange.DeviceReachInternet, textVPNDeviceReachNet)}
	keyWay := []kittui.Choice{choice(deviceKeyMade, textVPNDeviceKeyMade), choice(deviceKeyOwn, textVPNDeviceKeyOwn)}
	f := m.newSettingsForm(formVPNDevice, textTitleVPNDevice, []kittui.FormField{
		textField(fieldVPNName, textFieldVPNDeviceName, textHintVPNDeviceName, ""),
		choiceField(fieldVPNKey, textFieldVPNDeviceKey, textHintVPNDeviceKey, keyWay, deviceKeyMade),
		textField(fieldVPNPubKey, textFieldVPNDevicePubKey, textHintVPNDevicePubKey, ""),
		choiceField(fieldVPNReach, textFieldVPNDeviceReach, textHintVPNDeviceReach, reach, hostchange.DeviceReachVPN),
		textField(fieldVPNDNS, textFieldVPNDeviceDNS, textHintVPNDeviceDNS, ""),
	})
	if f != nil {
		f.form.SetLead(textLeadVPNDevice)
	}
	return f
}

// submitVPNDevice checks the input with the functions of the action, each problem at its field, then asks for the change.
func (m *Model) submitVPNDevice(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t := m.text
	bad := func(field, cause string) tea.Cmd {
		f.problems(kittui.FormProblem{Field: kittui.FieldID(field), Cause: cause, NextStep: t.Lookup(textFormFix)})
		return nil
	}
	name, key, dns := strings.TrimSpace(v[fieldVPNName].Text), strings.TrimSpace(v[fieldVPNPubKey].Text), strings.TrimSpace(v[fieldVPNDNS].Text)
	own, internet := v[fieldVPNKey].Choice == deviceKeyOwn, v[fieldVPNReach].Choice == hostchange.DeviceReachInternet
	if err := vpnhub.CheckMemberName(name); err != nil {
		return bad(fieldVPNName, err.Error())
	}
	switch {
	case own && vpnhub.CheckKey(key) != nil:
		return bad(fieldVPNPubKey, t.Lookup(textProblemDeviceKeyBad))
	case !own && key != "":
		return bad(fieldVPNPubKey, t.Lookup(textProblemDeviceKeyOnly))
	case !internet && dns != "":
		return bad(fieldVPNDNS, t.Lookup(textProblemDeviceDNSOnly))
	case internet && dns == "":
		return bad(fieldVPNDNS, t.Lookup(textProblemDeviceDNSNeeds))
	}
	args := []string{name, hostchange.DeviceReachVPN}
	if internet {
		if _, err := vpnhub.CheckDNSServer(dns); err != nil {
			return bad(fieldVPNDNS, err.Error())
		}
		args = []string{name, hostchange.DeviceReachInternet, dns}
	}
	question := t.Lookup(textAskVPNDevice, kittui.Escape(name))
	if own {
		args, question = append(args, key), t.Lookup(textAskVPNDeviceOwn, kittui.Escape(name))
	}
	ask := hostAsk{id: hostchange.ActionVPNDeviceAdd, args: args, question: question, capture: &bytes.Buffer{},
		shown: func(out []byte) bool { return m.showDevice(name, out) },
		then:  func(bool) tea.Cmd { return m.readVPN() }}
	if internet {
		ask.note = t.Lookup(textNoteVPNDeviceNet)
	}
	if m.askHost(ask, f) {
		m.dropForm()
	}
	return nil
}

// captured wraps the end of a run whose standard error is captured: the buffer is overwritten when the run is over, and
// a change that stood shows the configuration it held instead of its result, then reads the lists again.
func (m *Model) captured(a hostAsk, plain func([]byte, error) tea.Cmd) func([]byte, error) tea.Cmd {
	return func(out []byte, err error) tea.Cmd {
		defer clear(a.capture.Bytes())
		if report, ok := parseReport(out); !ok || report.Result != hostchange.ResultApplied || a.shown == nil || !a.shown(a.capture.Bytes()) {
			return plain(out, err)
		}
		return tea.Batch(m.loadSystem(true), m.afterHostChange(), a.then(true))
	}
}

// showDevice shows the configuration that the output of the change holds, and says whether it held one.
func (m *Model) showDevice(name string, out []byte) bool {
	conf := vpnhub.DeviceConfigOf(out)
	if conf == nil {
		return false
	}
	m.showDeviceConfig(name, conf, "")
	return true
}

// showDeviceConfig shows the configuration of a device, with a private key of qhost also as a QR code. saved names the
// file it was written to. The dialog is the only holder of conf: every answer but the one that asks for a file
// overwrites it. It fills the workspace, as the box of the kit is too narrow for the code.
func (m *Model) showDeviceConfig(name string, conf []byte, saved string) {
	t := m.text
	_, err := vpnhub.PrivateKeyOf(conf)
	made := err == nil
	var lines []kittui.DialogLine
	if made {
		if code, err := qrcode.Encode(conf); err == nil {
			for _, l := range strings.Split(strings.TrimRight(code.Terminal(), "\n"), "\n") {
				lines = append(lines, kittui.DialogLine{Text: l})
			}
		}
		lines = append(lines, kittui.DialogLine{Text: t.Lookup(textVPNDeviceScan), Style: kittui.StyleHint})
	}
	note := kittui.DialogLine{Text: t.Lookup(textVPNDeviceOwnNote), Style: kittui.StyleHint}
	if made {
		note = kittui.DialogLine{Text: t.Lookup(textVPNDeviceOnce), Style: kittui.StyleWarn}
	}
	lines = append(lines, kittui.DialogLine{}, note, kittui.DialogLine{})
	for _, l := range strings.Split(strings.TrimSpace(string(conf)), "\n") {
		lines = append(lines, kittui.DialogLine{Text: l})
	}
	if saved != "" {
		lines = append(lines, kittui.DialogLine{}, kittui.DialogLine{Text: t.Lookup(textVPNDeviceSaved, kittui.Escape(saved)), Style: kittui.StyleHint})
	}
	dialog, err := newDialog(kittui.DialogSpec{Title: textTitleVPNDeviceShown, Question: t.Lookup(textVPNDeviceShown, kittui.Escape(name)),
		Notice: true, Details: lines, Default: actNo, Answers: []kittui.Answer{{Action: actNo, Label: textAnswerClose},
			{Action: actYes, Label: textAnswerVPNDeviceFile}},
		Keys: kittui.DialogKeys{Enter: actEnter, Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown}}, m.pageKeys(), t)
	if err != nil {
		clear(conf)
		m.failure = t.Lookup(kittui.TextError, err.Error())
		return
	}
	m.modal = &modal{kind: modalAsk, screen: titleScreen(textTitleVPNDeviceShown), dialog: dialog, full: true, drop: func() { clear(conf) },
		yes: func() tea.Cmd { m.askDeviceFile(name, conf, ""); return nil }}
}

// askDeviceFile asks for the path of the file for the configuration, with the same rules as --file of the command
// line: a new file, mode 0600, owned by the admin. problem says why the last path did not do. Backing out shows the
// configuration again, so a wrong path never costs the only copy.
func (m *Model) askDeviceFile(name string, conf []byte, problem string) {
	t := m.text
	question := t.Lookup(textVPNDeviceFileAsk)
	if problem != "" {
		question = t.Lookup(textVPNDeviceFileAgain, kittui.Escape(problem)) + " " + question
	}
	dialog, err := newDialog(kittui.DialogSpec{Title: textTitleVPNDeviceFile, Question: question, Input: &kittui.DialogInput{},
		Answers: []kittui.Answer{{Action: actEnter, Label: textAnswerVPNDeviceWrite}, {Action: actNo, Label: textAnswerCancel}},
		Default: actEnter, Keys: kittui.DialogKeys{Enter: actEnter}}, m.pageKeys(), t)
	if err != nil {
		m.showDeviceConfig(name, conf, "")
		m.failure = t.Lookup(kittui.TextError, err.Error())
		return
	}
	back := func() tea.Cmd { m.showDeviceConfig(name, conf, ""); return nil }
	m.modal = &modal{kind: modalAsk, screen: titleScreen(textTitleVPNDeviceFile), dialog: dialog, on: map[kittui.ActionID]func() tea.Cmd{actNo: back},
		input: func(typed string) tea.Cmd {
			path := strings.TrimSpace(typed)
			err := vpnhub.CheckConfigPath(path)
			if path == "" {
				m.askDeviceFile(name, conf, "")
				return nil
			}
			if err == nil {
				uid, gid := 0, 0
				if m.euid() == 0 {
					uid, gid = vpnhub.SudoOwner()
				}
				err = vpnhub.WriteConfigFile(path, conf, uid, gid)
			}
			if err != nil {
				m.askDeviceFile(name, conf, err.Error())
				return nil
			}
			m.showDeviceConfig(name, conf, path)
			return nil
		}}
}
