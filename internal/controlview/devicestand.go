package controlview

import (
	"slices"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// proposedDevice is what 'qhost control device propose' and 'import' print; only the first one makes a text.
type proposedDevice struct {
	Name        string      `json:"name"`
	Fingerprint string      `json:"fingerprint"`
	Text        string      `json:"text"`
	Hosts       []deviceRow `json:"hosts"`
}

// deviceRow is one host of that output. Code is the code of the reason.
type deviceRow struct {
	Name    string `json:"name"`
	State   string `json:"state"`
	Outcome string `json:"outcome"`
	Reason  string `json:"reason"`
	Code    string `json:"code"`
}

// missing says the host has no proposal for the device and would get one.
func (r deviceRow) missing() bool { return r.State == control.DeviceNotProposed && r.Code == "" }

// deviceStand is how a device stands on a host: in a word, why, and what a person does next. Why and next may be empty.
type deviceStand struct {
	word, why, next string
	warn            bool
}

// waiting says the host came with a list and has not let this control station in yet.
func waiting(h control.HostEntry) bool { return h.Admission != "" }

// admissionWords are the states of a new device in words, besides those of a proposal.
var admissionWords = map[string]kittui.TextID{
	control.DeviceNotProposed: textCtlDevNotProposed, control.DeviceNotRead: textCtlDevNotRead, control.DeviceUnclear: textCtlDevUnclear,
	control.DeviceTokenOnly: textCtlDevTokenOnly, control.DeviceAdmitted: textCtlDevAdmitted,
}

func (m *View) admissionWord(state string) string {
	if id, ok := admissionWords[state]; ok {
		return m.Text().Lookup(id)
	}
	word, _ := m.ctlState(state)
	return word
}

// admissionStand is the stand of this control station on a host that has not let it in, by the state the list named last.
func (m *View) admissionStand(state string) deviceStand {
	t := m.Text()
	s := deviceStand{word: m.admissionWord(state), warn: true}
	switch state {
	case control.ProposalOpen, control.ProposalApproving:
		s.next = t.Lookup(textCtlDevNextOpenHere)
	case control.ProposalApplied:
		s.next = t.Lookup(textCtlDevNextApplied) + " " + t.Lookup(textCtlDevNextTokenHere)
	case control.ProposalRejected, control.DeviceTokenOnly:
		s.next = t.Lookup(textCtlDevNextTokenHere)
	case control.DeviceAdmitted:
		s.warn = false
	default:
		s.next = t.Lookup(textCtlDevNextAgainHere)
	}
	return s
}

// proposedStand is the stand of a new device on a host of this control station.
func (m *View) proposedStand(r deviceRow) deviceStand {
	t := m.Text()
	s := deviceStand{word: m.admissionWord(r.State), warn: true}
	switch {
	case r.missing():
		return deviceStand{word: t.Lookup(textCtlDevGets)}
	case r.Code == control.CodeCoupledReadOnly:
		s.why, s.next = t.Lookup(textCtlWhyReadOnly), t.Lookup(textCtlDevNextToken)
	case r.State == control.DeviceTokenOnly:
		s.why, s.next = t.Lookup(textCtlDevWhyOld), t.Lookup(textCtlDevNextUpdate)+" "+t.Lookup(textCtlDevNextToken)
	case r.State == control.DeviceUnclear:
		s.why, s.next = t.Lookup(textCtlWhyUnclear), t.Lookup(textCtlDevNextAgain)
	case r.Code == control.CodeCoupledRefused:
		s.why, s.next = t.Lookup(textCtlWhyRefused, kittui.Escape(r.Reason)), t.Lookup(textCtlDevNextRefused)
	case slices.Contains(relayReasons, r.Code):
		s.why, s.next = m.reasonText(r.Code)
	case r.Code != "":
		s.why, s.next = m.ctlFailure(control.NewError(r.Code, r.Reason))
	case r.State == control.ProposalOpen:
		s.next = t.Lookup(textCtlDevNextOpen)
	case r.State == control.ProposalApplied, r.State == control.ProposalApproving:
		s.warn = false
	case r.State == control.ProposalRejected:
		if r.Reason != "" {
			s.why = t.Lookup(textCtlPropAdmin, kittui.Escape(r.Reason))
		}
		s.next = t.Lookup(textCtlDevNextToken)
	default:
		s.next = t.Lookup(textCtlDevNextAgain)
	}
	return s
}

// listedStand is what a list changes for a host on the new device.
func (m *View) listedStand(r deviceRow) deviceStand {
	t := m.Text()
	switch r.Outcome {
	case control.DeviceHostNew:
		return deviceStand{word: t.Lookup(textCtlDevHostNew)}
	case control.DeviceHostUpdated:
		return deviceStand{word: t.Lookup(textCtlDevHostUpdated)}
	case control.DeviceHostKept:
		return deviceStand{word: t.Lookup(textCtlDevHostKept)}
	case control.DeviceHostConflict:
		return deviceStand{word: t.Lookup(textCtlDevHostConflict), why: t.Lookup(textCtlDevWhyConflict), next: t.Lookup(textCtlDevNextConflict), warn: true}
	}
	s := m.admissionStand(r.State)
	s.word = t.Lookup(textCtlDevHostSkipped, s.word)
	return s
}

// importedStand is the stand on a host of the list once it was asked.
func (m *View) importedStand(r deviceRow) deviceStand {
	switch {
	case r.Outcome == control.DeviceHostConflict || r.Outcome == control.DeviceHostSkipped:
		return m.listedStand(r)
	case r.Code != "":
		s := deviceStand{word: m.unreachableWord(r.Code), warn: true}
		s.why, s.next = m.reasonText(r.Code)
		return s
	}
	return m.admissionStand(r.State)
}

// standLines lists the hosts for a dialog, those that stand alike together, with one next step for all of them. Each group
// follows an empty line.
func standLines(t kittui.Translator, rows []deviceRow, stand func(deviceRow) deviceStand) []kittui.DialogLine {
	var stands []deviceStand
	names := map[deviceStand][]string{}
	for _, r := range rows {
		s := stand(r)
		if names[s] == nil {
			stands = append(stands, s)
		}
		names[s] = append(names[s], kittui.Escape(r.Name))
	}
	var out []kittui.DialogLine
	for _, s := range stands {
		tone := kittui.StyleText
		if s.warn {
			tone = kittui.StyleWarn
		}
		out = append(out, kittui.DialogLine{}, kittui.DialogLine{Text: s.word + ": " + strings.Join(names[s], ", "), Style: tone})
		if s.why != "" {
			out = append(out, kittui.DialogLine{Text: s.why})
		}
		if s.next != "" {
			out = append(out, kittui.DialogLine{Text: t.Lookup(textCtlNextStep, s.next), Style: kittui.StyleHint})
		}
	}
	return out
}

// controlWaitingLines say how this control station stands on a host that has not let it in.
func (m *View) controlWaitingLines(h control.HostEntry, w int) []string {
	t, s := m.Text(), m.admissionStand(h.Admission)
	out := append([]string{""}, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textCtlWaitWhy), w)...)
	if s.next == "" {
		return out
	}
	return append(append(out, ""), m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textCtlNextStep, s.next), w)...)
}
