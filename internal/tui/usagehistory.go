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
// sit in Settings > General after that switch and are read together with it.

// The fields of the General form for the usage history.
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

// historyFields are the fields of the General form: four, or one read-only line naming the broken file.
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

// historyChange compares the form with the settings read and returns the arguments after qhost that set what
// changed, or nil when nothing did. A text that is no duration is returned as the cause to show; the bounds and
// the order of the tiers are the host service's to check.
func (m *Model) historyChange(v map[kittui.FieldID]kittui.FormValue) (args []string, cause string) {
	h := m.free.hist
	if !h.known {
		return nil, ""
	}
	args = []string{"host", "usage-history-settings", "set"}
	if on := v[fieldHistory].Choice == histChoiceOn; on != h.cur.Enabled {
		args = append(args, "--enabled="+strconv.FormatBool(on))
	}
	for _, f := range []struct {
		id, flag string
		label    kittui.TextID
		cur      int64
	}{{fieldHistoryRaw, "--raw", textFieldHistoryRaw, h.cur.RawSeconds}, {fieldHistoryMinutes, "--minutes", textFieldHistoryMinutes, h.cur.MinuteSeconds},
		{fieldHistoryHours, "--hours", textFieldHistoryHours, h.cur.HourSeconds}} {
		text := strings.TrimSpace(v[kittui.FieldID(f.id)].Text)
		d, err := control.ParseRetention(text)
		if err != nil {
			return nil, m.text.Lookup(textHistBadDuration, m.text.Lookup(f.label), kittui.Escape(text))
		}
		if int64(d.Seconds()) != f.cur {
			args = append(args, f.flag, text)
		}
	}
	if len(args) == 3 {
		return nil, ""
	}
	return append(args, "--output", "json"), ""
}

// askHistory asks to change the settings; y runs the command through sudo and reads the settings again. then runs
// after the question ended however it ended.
func (m *Model) askHistory(args []string, then func()) {
	t := m.text
	m.askSudo(sudoAsk{title: textTitleHistory, question: t.Lookup(textAskHistory), consequence: t.Lookup(textWhatHistory), args: args, drop: then,
		done: func(r sudoRun) tea.Cmd {
			defer then()
			var v map[string]any
			if !r.decode(&v) {
				m.failAs("history", r.problem)
				return nil
			}
			m.msgs.Settle("history")
			m.done(t.Lookup(textHistSaved))
			return m.readFreeSwitch()
		}})
}
