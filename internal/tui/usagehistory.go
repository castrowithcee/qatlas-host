package tui

import (
	"context"
	"errors"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The settings of the usage history (on or off, and how long each resolution is kept) are read from the host
// service and changed with `sudo qhost host usage-history-settings set`, as the switch for free proposals is. They
// sit in Settings > Host after that switch and are read together with it.

// The fields of Settings > Host for the usage history.
const (
	fieldHistory        = "history"
	fieldHistoryRaw     = "history.raw"
	fieldHistoryMinutes = "history.minutes"
	fieldHistoryHours   = "history.hours"
)

// HistorySettings reads the settings of the usage history from the host service. A HostProposals that also
// implements it makes the interface show the settings; HostChannel does.
type HistorySettings interface {
	UsageHistorySettings(ctx context.Context) (control.HostUsageHistorySettings, error)
}

func (h *HostChannel) UsageHistorySettings(ctx context.Context) (res control.HostUsageHistorySettings, err error) {
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.HostUsageHistorySettingsCommand, nil, &res)
	return res, err
}

// histState is the last read of the settings. known is false until one worked. broken holds the message of the
// host service when the settings file cannot be used; the form then shows it and offers no change.
type histState struct {
	known  bool
	broken string
	cur    control.HostUsageHistorySettings
}

// readHistory reads the settings off the event loop; the answer comes with that of the free switch.
func readHistory(ctx context.Context, h HostProposals) histState {
	r, ok := h.(HistorySettings)
	if !ok {
		return histState{}
	}
	res, err := r.UsageHistorySettings(ctx)
	var remote *control.Error
	switch {
	case err == nil:
		return histState{known: true, cur: res}
	case errors.As(err, &remote) && remote.Code == control.CodeNoHistory:
		return histState{broken: remote.Message}
	}
	return histState{}
}

// historyFields are the fields of Settings > Host: four, or one read-only line naming the broken file.
func (m *Model) historyFields() []kittui.FormField {
	h := m.free.hist
	if h.broken != "" {
		return []kittui.FormField{{ID: fieldHistory, Kind: kittui.FieldReadOnly, Label: textFieldHistory, Hint: textHintHistoryBroken,
			Value: kittui.FormValue{Text: h.broken}}}
	}
	if !h.known {
		return nil
	}
	on := histChoiceOff
	if h.cur.Enabled {
		on = histChoiceOn
	}
	return []kittui.FormField{
		{ID: fieldHistory, Kind: kittui.FieldChoice, Label: textFieldHistory, Hint: textHintHistory,
			Choices: []kittui.Choice{choice(histChoiceOn, textHistOn), choice(histChoiceOff, textHistOff)}, Value: kittui.FormValue{Choice: kittui.ChoiceID(on)}},
		textField(fieldHistoryRaw, textFieldHistoryRaw, textHintHistoryRaw, control.FormatRetention(h.cur.RawSeconds)),
		textField(fieldHistoryMinutes, textFieldHistoryMinutes, textHintHistoryMinutes, control.FormatRetention(h.cur.MinuteSeconds)),
		textField(fieldHistoryHours, textFieldHistoryHours, textHintHistoryHours, control.FormatRetention(h.cur.HourSeconds)),
	}
}

// The values of the on and off field.
const (
	histChoiceOn  = "on"
	histChoiceOff = "off"
)

// historyChange is the change of the settings of the usage history that v asks for, none where they are those read. A text
// that is no duration is a problem; the bounds and the order of the tiers are the host service's to check.
func (m *Model) historyChange(v fieldValues) (changes []paneChange, problems []kittui.FormProblem) {
	h := m.free.hist
	if _, ok := v[fieldHistory]; !ok || !h.known {
		return nil, nil
	}
	args, want := []string{"host", "usage-history-settings", "set"}, h.cur
	c := paneChange{fields: []kittui.FieldID{fieldHistory}}
	var lead []string
	if want.Enabled = v[fieldHistory].Choice == histChoiceOn; want.Enabled != h.cur.Enabled {
		args = append(args, "--enabled="+strconv.FormatBool(want.Enabled))
		word := func(on bool) string {
			if on {
				return m.text.Lookup(textHistOn)
			}
			return m.text.Lookup(textHistOff)
		}
		lead = append(lead, m.changeLine(textFieldHistory, word(h.cur.Enabled), word(want.Enabled)))
	}
	for _, f := range []struct {
		id, flag string
		label    kittui.TextID
		value    *int64
	}{{fieldHistoryRaw, "--raw", textFieldHistoryRaw, &want.RawSeconds}, {fieldHistoryMinutes, "--minutes", textFieldHistoryMinutes, &want.MinuteSeconds},
		{fieldHistoryHours, "--hours", textFieldHistoryHours, &want.HourSeconds}} {
		c.fields = append(c.fields, kittui.FieldID(f.id))
		text := strings.TrimSpace(v[kittui.FieldID(f.id)].Text)
		d, err := control.ParseRetention(text)
		if err != nil {
			problems = append(problems, m.bad(f.id, textHistBadDuration, m.text.Lookup(f.label), kittui.Escape(text)))
			continue
		}
		if now := int64(d.Seconds()); now != *f.value {
			args = append(args, f.flag, text)
			lead = append(lead, m.changeLine(f.label, control.FormatRetention(*f.value), control.FormatRetention(now)))
			*f.value = now
		}
	}
	if len(lead) == 0 || len(problems) > 0 {
		return nil, problems
	}
	args = append(args, "--output", "json")
	c.ask = func(then func()) { m.askHistory(args, lead, want, then) }
	return []paneChange{c}, nil
}

// askHistory asks to change the settings; y runs the command through sudo and reads the settings again. then runs
// after the question ended however it ended.
func (m *Model) askHistory(args, change []string, want control.HostUsageHistorySettings, then func()) {
	t := m.text
	m.askSudo(sudoAsk{title: textTitleHistory, question: t.Lookup(textAskHistory), consequence: t.Lookup(textWhatHistory), lead: dialogLines(change), args: args, drop: then,
		done: func(r sudoRun) tea.Cmd {
			defer then()
			var v map[string]any
			if !r.decode(&v) {
				m.failAs("history", r.problem)
				return nil
			}
			m.msgs.Settle("history")
			if m.free.hist.known {
				m.free.hist.cur = want // until the read below answers
			}
			m.done(t.Lookup(textHistSaved))
			return m.readFreeSwitch()
		}})
}
