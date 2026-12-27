package controlview

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// Host > Control stations replaces the key of this host as a control station with `sudo qhost control rekey`. It
// goes through the question with the exact command and y, like every change of the host, and the result lists the
// hosts that still accept only the older key with the cause and the next step.

// stationRekeyArgs are the arguments of the command; the JSON output is what the result is read from.
var stationRekeyArgs = []string{"control", "rekey", "--confirm", "--output", "json"}

// rekeyRow is one host of the output of the command.
type rekeyRow struct {
	Name    string `json:"name"`
	Station string `json:"station"`
	Result  string `json:"result"`
	Reason  string `json:"reason"`
}

func (m *View) AskRekey() tea.Cmd {
	t := m.Text()
	m.AskCommand(Question{Title: tuiparts.TextTitleHostChange, Text: t.Lookup(textAskStationRekey), Consequence: t.Lookup(textWhatStationRekey),
		Lead: dialogLines([]string{t.Lookup(textStationRekeyLost)})},
		Command{Args: stationRekeyArgs, Done: m.changed(textStationRekeyFailed, m.stationRekeyed)})
	return nil
}

// stationRekeyed shows the result of the swap; false when the command printed no list of hosts.
func (m *View) stationRekeyed(out []byte) bool {
	var rows []rekeyRow
	if !decode(out, &rows) {
		return false
	}
	t := m.Text()
	var open []rekeyRow
	for _, r := range rows {
		if r.Result != "swapped" {
			open = append(open, r)
		}
	}
	if len(rows) == 0 {
		m.Notice(t.Lookup(textStationRekeyNone), dialogLines([]string{t.Lookup(textStationRekeyNoneNote)}))
		return true
	}
	lines := dialogLines([]string{t.Lookup(textStationRekeyDone, len(rows)-len(open), len(rows))})
	if len(open) > 0 {
		lines = append(lines, kittui.DialogLine{}, kittui.DialogLine{Text: t.Lookup(textStationRekeyOpen, len(open)), Style: kittui.StyleWarn})
		for _, r := range open {
			reason, next := m.rekeyReason(r.Reason)
			lines = append(lines, kittui.DialogLine{}, kittui.DialogLine{Text: t.Lookup(textStationRekeyHost, kittui.Escape(r.Name), kittui.Escape(r.Station), reason)},
				kittui.DialogLine{Text: t.Lookup(textCtlNextStep, next), Style: kittui.StyleHint})
		}
	}
	m.Notice(t.Lookup(textStationRekeyTitle), append(lines, kittui.DialogLine{}, kittui.DialogLine{Text: t.Lookup(textStationRekeyLost), Style: kittui.StyleHint}))
	return true
}

// rekeyReason is the cause and the next step of an open host, from the reason of the command, "refused (code)" for
// a refusal; the words are those of the command line.
func (m *View) rekeyReason(reason string) (cause, next string) {
	t := m.Text()
	word, code, _ := strings.Cut(strings.TrimSuffix(reason, ")"), " (")
	id := map[string][2]kittui.TextID{
		"no-connection": {textRkWhyNoConn, textRkNextAgain}, "timeout": {textRkWhyTimeout, textRkNextAgain},
		"invalid-answer": {textRkWhyInvalid, textRkNextAgain}, "host-key": {textRkWhyHostKey, textRkNextHostKey},
		"rejected": {textRkWhyReject, textRkNextCouple}, "unclear": {textRkWhyUnclear, textRkNextAgain},
		control.HostWaiting: {textRkWhyWaiting, textRkNextWaiting},
		"not-saved":         {textRkWhyNotSaved, textRkNextNotSaved},
		"refused":           {textRkWhyRefused, textRkNextRefused},
	}[word]
	if id == ([2]kittui.TextID{}) {
		return t.Lookup(textRkWhyOther, kittui.Escape(reason)), t.Lookup(textRkNextAgain)
	}
	if word == "refused" {
		switch code {
		case control.CodeBadRequest:
			id[1] = textRkNextOld
		case control.CodeNotRekeyable:
			id[1] = textRkNextRemove
		case control.CodeNotAllowed:
			id[1] = textRkNextCouple
		}
	}
	return t.Lookup(id[0]), t.Lookup(id[1])
}
