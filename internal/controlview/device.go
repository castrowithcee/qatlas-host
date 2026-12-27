package controlview

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/devicetext"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// Add device leads through the three steps of 'qhost control device', which a person runs in turn on two control
// stations: the new one makes its text, the coupled one proposes it to its hosts and makes the list of them, and the new
// one takes that list. Nothing is kept between the steps, so each one can be run again.

const ActCtlDevice kittui.ActionID = "ctldevice"

// DeviceHint is the key of Add device, which acts in the list also while it is empty.
func DeviceHint() kittui.Hint {
	return kittui.Hint{Action: ActCtlDevice, Label: TextKeyCtlDevice, Priority: 3}
}

// The choices of the forms.
const (
	deviceStepName    = "name"
	deviceStepPropose = "propose"
	deviceStepList    = "list"

	deviceRoleOpen = "open"
	deviceAllHosts = "all"
)

// ctlDevice is what the form of the role is about: the text of the new device and what it says.
type ctlDevice struct {
	text string
	req  devicetext.Request
}

// openDevice asks which step this control station is at, and starts at the likely one.
func (m *View) openDevice() tea.Cmd {
	step := deviceStepPropose
	switch {
	case len(m.entries) == 0:
		step = deviceStepName
	case !slices.ContainsFunc(m.entries, func(h control.HostEntry) bool { return !waiting(h) }):
		step = deviceStepList
	}
	return m.ask(formCtlDevice, textTitleCtlDevice, textLeadCtlDevice, []kittui.FormField{choiceField("step", textFieldCtlDevStep, textHintCtlDevStep,
		[]kittui.Choice{choice(deviceStepName, textCtlDevStepName), choice(deviceStepPropose, textCtlDevStepPropose), choice(deviceStepList, textCtlDevStepList)}, step)})
}

// submitDevice takes the values of a form of these steps.
func (m *View) submitDevice(kind formKind, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	switch kind {
	case formCtlDeviceName:
		return m.submitDeviceName(strings.TrimSpace(v["name"].Text))
	case formCtlDeviceText:
		return m.submitDeviceText(v["text"].Text)
	case formCtlDeviceRole:
		return m.submitDeviceRole(v)
	case formCtlDeviceImport:
		return m.submitDeviceList(v["text"].Text)
	}
	m.DropForm()
	switch v["step"].Choice {
	case deviceStepPropose:
		return m.ask(formCtlDeviceText, textTitleCtlDevText, textLeadCtlDevText, []kittui.FormField{pastedField(textFieldCtlDevText, textHintCtlDevText)})
	case deviceStepList:
		return m.ask(formCtlDeviceImport, textTitleCtlDevImport, textLeadCtlDevImport, []kittui.FormField{pastedField(textFieldCtlDevList, textHintCtlDevList)})
	}
	return m.ask(formCtlDeviceName, textTitleCtlDevName, textLeadCtlDevName, []kittui.FormField{textField("name", textFieldCtlDevName, textHintCtlDevName, "")})
}

// pastedField takes a text of several lines, which it shows as their number only.
func pastedField(label, hint kittui.TextID) kittui.FormField {
	return kittui.FormField{ID: "text", Kind: kittui.FieldMaskedBlock, Label: label, Hint: hint}
}

func (m *View) submitDeviceName(name string) tea.Cmd {
	if !control.ValidStationID(name) {
		m.Problems(m.bad("name", textProblemCtlDevName))
		return nil
	}
	m.DropForm()
	t := m.Text()
	m.AskCommand(Question{Title: tuiparts.TextTitleHostChange, Text: t.Lookup(textAskCtlDevName, name), Consequence: t.Lookup(textWhatCtlDevName)},
		Command{Args: []string{"control", "device", "request", "--output", "json", name}, Done: func(out []byte, err error) tea.Cmd {
			var res control.DeviceRequestResult
			if !decode(out, &res) || res.Text == "" {
				m.CommandFailed(textCtlDevFailed, out, err)
				return nil
			}
			m.ShowText(textTitleCtlDevShown, t.Lookup(textCtlDevShown, kittui.Escape(res.Name)), slices.Concat([]kittui.DialogLine{
				{Text: t.Lookup(textCtlDevKey, kittui.Escape(res.Fingerprint))}, {}, {Text: t.Lookup(textCtlDevShownNext), Style: kittui.StyleHint}, {}},
				textLines(res.Text)), devicetext.Compact(res.Text))
			return nil
		}})
	return nil
}

// textLines are the lines of a text one device takes to the other. White space in it counts for nothing.
func textLines(text string) []kittui.DialogLine {
	lines := strings.Split(devicetext.Wrap(text), "\n")
	for i := range lines {
		lines[i] = kittui.Escape(lines[i])
	}
	return dialogLines(lines)
}

// submitDeviceText shows whose text was pasted and asks for the role.
func (m *View) submitDeviceText(text string) tea.Cmd {
	req, err := devicetext.DecodeRequest(text)
	if err != nil {
		m.Problems(m.bad("text", textProblemCtlDevText, err.Error()))
		return nil
	}
	m.DropForm()
	m.dev = ctlDevice{text: devicetext.Compact(text), req: req}
	shown := func(id string, label kittui.TextID, value string) kittui.FormField {
		return kittui.FormField{ID: kittui.FieldID(id), Kind: kittui.FieldReadOnly, Label: label, Value: kittui.FormValue{Text: value}}
	}
	fields := []kittui.FormField{shown("device", textFieldCtlDevice, req.Name), shown("key", textFieldCtlDevKey, req.Fingerprint()),
		choiceField("role", textFieldCtlDevRole, textHintCtlDevRole, []kittui.Choice{choice(deviceRoleOpen, textCtlDevRoleOpen),
			choice(control.StationRoleRead, tuiparts.TextRoleRead), choice(control.StationRolePropose, tuiparts.TextRolePropose)}, deviceRoleOpen)}
	if groups := m.groupNames(); len(groups) > 0 {
		choices := []kittui.Choice{choice(deviceAllHosts, textCtlDevAll)}
		for _, g := range groups {
			choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(groupChoiceOld + g), Label: dataLabel(kittui.Escape(g))})
		}
		fields = append(fields, choiceField("group", textFieldCtlDevGroup, textHintCtlDevGroup, append(choices, choice(groupChoiceNone, textCtlNoGroup)), deviceAllHosts))
	}
	return m.ask(formCtlDeviceRole, textTitleCtlDevRole, textLeadCtlDevRole, append(fields, textField("reason", textFieldCtlReason, textHintCtlReason, "")))
}

// submitDeviceRole asks the hosts how the device stands there, which changes nothing, and then for the proposals.
func (m *View) submitDeviceRole(v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	role, reason := string(v["role"].Choice), strings.TrimSpace(v["reason"].Text)
	var ps []kittui.FormProblem
	if role == deviceRoleOpen {
		ps = append(ps, m.bad("role", textProblemCtlDevRole))
	}
	if !validCtlReason(reason) {
		ps = append(ps, m.bad("reason", textProblemCtlReason))
	}
	if len(ps) > 0 {
		m.Problems(ps...)
		return nil
	}
	m.DropForm()
	args := []string{"control", "device", "propose", "--stdin", "--output", "json", "--role=" + role}
	switch group := string(v["group"].Choice); {
	case group == groupChoiceNone:
		args = append(args, "--group=")
	case strings.HasPrefix(group, groupChoiceOld):
		args = append(args, "--group="+strings.TrimPrefix(group, groupChoiceOld))
	}
	if reason != "" {
		args = append(args, "--reason="+reason)
	}
	d := m.dev
	return m.RunCommand(Command{Args: append(slices.Clone(args), "--plan"), Secret: d.input(), Done: func(out []byte, err error) tea.Cmd {
		var res proposedDevice
		if !decode(out, &res) || res.Name == "" {
			m.CommandFailed(textCtlDevFailed, out, err)
			return nil
		}
		m.askDevicePropose(d, role, append(slices.Clone(args), "--confirm"), res.Hosts)
		return nil
	}})
}

// input is the text as the standard input of a command, which is overwritten after it.
func (d ctlDevice) input() []byte { return []byte(d.text + "\n") }

// askDevicePropose shows how the device stands on each host and asks for the proposals and the list.
func (m *View) askDevicePropose(d ctlDevice, role string, args []string, hosts []deviceRow) {
	t, n := m.Text(), 0
	for _, h := range hosts {
		if h.missing() {
			n++
		}
	}
	question := t.Lookup(textAskCtlDevList, d.req.Name)
	if n > 0 {
		question = t.Lookup(textAskCtlDevPropose, d.req.Name, RoleWord(t, role), n)
	}
	lead := append([]kittui.DialogLine{{Text: t.Lookup(textCtlDevKey, d.req.Fingerprint())}}, standLines(t, hosts, m.proposedStand)...)
	m.AskCommand(Question{Title: textTitleCtlDevAsk, Text: question, Consequence: t.Lookup(textWhatCtlDevPropose), Lead: lead},
		Command{Args: args, Secret: d.input(), Done: func(out []byte, err error) tea.Cmd {
			var res proposedDevice
			if !decode(out, &res) || res.Text == "" {
				m.CommandFailed(textCtlDevFailed, out, err)
				return nil
			}
			lines := append([]kittui.DialogLine{{Text: t.Lookup(textCtlDevListNext, kittui.Escape(res.Name)), Style: kittui.StyleHint}}, standLines(t, res.Hosts, m.proposedStand)...)
			m.ShowText(textTitleCtlDevList, t.Lookup(textCtlDevListOf, kittui.Escape(res.Name)), slices.Concat(lines, []kittui.DialogLine{{}}, textLines(res.Text)), devicetext.Compact(res.Text))
			return nil
		}})
}

// submitDeviceList shows what the list changes here, which asks no host, and then asks to take it.
func (m *View) submitDeviceList(text string) tea.Cmd {
	if _, err := devicetext.DecodeList(text); err != nil {
		m.Problems(m.bad("text", textProblemCtlDevList, err.Error()))
		return nil
	}
	m.DropForm()
	args := []string{"control", "device", "import", "--stdin", "--output", "json"}
	d := ctlDevice{text: devicetext.Compact(text)}
	return m.RunCommand(Command{Args: append(slices.Clone(args), "--plan"), Secret: d.input(), Done: func(out []byte, err error) tea.Cmd {
		var res proposedDevice
		if !decode(out, &res) || len(res.Hosts) == 0 {
			m.CommandFailed(textCtlDevFailed, out, err)
			return nil
		}
		m.askDeviceImport(d, append(slices.Clone(args), "--confirm"), res)
		return nil
	}})
}

func (m *View) askDeviceImport(d ctlDevice, args []string, preview proposedDevice) {
	t, n := m.Text(), 0
	for _, h := range preview.Hosts {
		if h.Outcome == control.DeviceHostNew {
			n++
		}
	}
	question := t.Lookup(textAskCtlDevAgain)
	if n > 0 {
		question = t.Lookup(textAskCtlDevImport, n)
	}
	lead := append([]kittui.DialogLine{{Text: t.Lookup(textCtlDevOwnKey, kittui.Escape(preview.Fingerprint))}}, standLines(t, preview.Hosts, m.listedStand)...)
	m.AskCommand(Question{Title: textTitleCtlDevTake, Text: question, Consequence: t.Lookup(textWhatCtlDevImport), Lead: lead},
		Command{Args: args, Secret: d.input(), Done: func(out []byte, err error) tea.Cmd {
			var res proposedDevice
			if !decode(out, &res) || len(res.Hosts) == 0 {
				m.CommandFailed(textCtlDevFailed, out, err)
				return nil
			}
			m.Notice(t.Lookup(textCtlDevTaken), standLines(t, res.Hosts, m.importedStand)[1:])
			return m.Read(false)
		}})
}
