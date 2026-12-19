package tui

import (
	"fmt"
	"slices"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
)

// controlHostView draws the view of the opened host, scrolled to the first shown line.
func (m *Model) controlHostView(width, height int) string {
	c := &m.ctl
	lines := m.controlHostLines(width)
	c.total, c.rows = len(lines), height
	c.top = max(min(c.top, c.total-c.rows), 0)
	if c.total > c.rows {
		m.scrollNote = fmt.Sprintf("%d/%d", c.top+c.rows, c.total)
	}
	m.textPart(func(steps int) { c.top = wheeled(c.top, c.total, c.rows, steps) }, width, height, 0)
	return strings.Join(lines[c.top:min(c.top+height, len(lines))], "\n")
}

// controlHostLines is the whole view of a host: its state with the cause and the next step, what it reported, and
// the pairing. The texts come from another host and are drawn as text only.
func (m *Model) controlHostLines(width int) []string {
	t := m.text
	h, ok := m.ctl.byID[m.ctl.openID]
	if !ok {
		return m.wrapped(detailMargin, kittui.StyleWarn, t.Lookup(textCtlGone), width)
	}
	lines := []string{"  " + m.styles.TitleLine(controlHostLabel(h), "", max(width-2, 1)), ""}
	panel := func(title kittui.TextID, build func(width int) []string) {
		lines = append(lines, m.framed(t.Lookup(title), "", width, 0, build)...)
	}
	panel(textCtlPanelState, func(w int) []string { return m.controlStateLines(h, w) })
	panel(textCtlPanelReading, func(w int) []string { return m.controlReadingLines(h, w) })
	if h.Usage.Available && len(h.Usage.Value.Filesystems) > 0 {
		panel(textCtlPanelDisks, func(w int) []string { return m.controlDiskLines(h.Usage.Value.Filesystems, w) })
	}
	if h.Alerts.Available && len(h.Alerts.Value) > 0 {
		panel(textCtlPanelAlerts, func(w int) []string { return m.controlAlertLines(h.Alerts.Value, w) })
	}
	panel(textCtlPanelStacks, func(w int) []string { return m.controlStackPanel(h, w) })
	panel(textCtlPanelPairing, func(w int) []string { return m.controlPairingLines(h, w) })
	panel(textCtlPanelBackupKeys, func(w int) []string { return m.controlBackupKeyLines(h, w) })
	panel(textCtlPanelProposals, func(w int) []string { return m.controlProposalLines(h, w) })
	return lines
}

func (m *Model) controlStateLines(h control.HostEntry, w int) []string {
	t := m.text
	tone := kittui.StyleWarn
	switch h.State {
	case control.HostReachable:
		tone = kittui.StyleOK
	case control.HostUnreachable:
		tone = kittui.StyleFail
	}
	word := m.controlWord(h)
	if h.State == control.HostUnreachable {
		word = t.Lookup(textCtlUnreachable)
	}
	out := m.panelFields([]field{{t.Lookup(textCtlFState), word, tone}, {t.Lookup(textCtlFChecked), m.controlChecked(h), kittui.StyleText}}, w)
	if h.State != control.HostUnreachable {
		return out
	}
	_, why, next := controlReason(h.Reason)
	reason := t.Lookup(why)
	if why == textCtlWhyOther {
		reason = t.Lookup(why, kittui.Escape(h.Reason))
	}
	if slices.Contains(relayReasons, h.Reason) {
		// With an address both ways failed. What qrelay said is text of another program, shown as text only.
		if h.Address != "" {
			reason = t.Lookup(textCtlWhyBoth) + " " + strings.ToLower(reason[:1]) + reason[1:]
		}
		if h.ReasonDetail != "" {
			reason += " " + t.Lookup(textCtlRelaySaid, kittui.Escape(h.ReasonDetail))
		}
	}
	out = append(out, "")
	out = append(out, m.wrapped(detailIndent, kittui.StyleText, reason, w)...)
	return append(append(out, ""), m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textCtlNextStep, t.Lookup(next)), w)...)
}

func (m *Model) controlReadingLines(h control.HostEntry, w int) []string {
	t := m.text
	none, na := t.Lookup(textNoValue), t.Lookup(textCtlNotAvail)
	version := none
	if h.Version.Available {
		version = h.Version.Value
	}
	fields := []field{{t.Lookup(textColCtlVersion), version, kittui.StyleText}}
	if h.Usage.Available {
		fields = append(fields, m.hostLoadFields(h.Usage.Value, none)...)
	} else {
		fields = append(fields, field{t.Lookup(textColCtlCPU), none, kittui.StyleText})
	}
	alerts := field{t.Lookup(textColCtlAlerts), na, kittui.StyleHint}
	if h.Alerts.Available {
		alerts = field{t.Lookup(textColCtlAlerts), fmt.Sprint(len(h.Alerts.Value)), kittui.StyleText}
	}
	fields = append(fields, alerts)
	fields = append(fields, m.controlBackupUpdateFields(h)...)
	out := m.panelFields(fields, w)
	if !h.Usage.Available {
		out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textCtlNoReadings), w)...)
	}
	return out
}

// usageFields are the readings of the load of a host that it gave.
func (m *Model) hostLoadFields(u control.HostUsageResult, none string) []field {
	t := m.text
	cpu, _, _ := usedShares(u, none)
	fields := []field{{t.Lookup(textColCtlCPU), cpu, kittui.StyleText}}
	if u.Cores > 0 {
		fields = append(fields, field{t.Lookup(textCtlFCores), fmt.Sprint(u.Cores), kittui.StyleText})
	}
	if l := u.Load; l != nil {
		fields = append(fields, field{t.Lookup(textCtlFLoad), fmt.Sprintf("%.2f / %.2f / %.2f", l.One, l.Five, l.Fifteen), kittui.StyleText})
	}
	return append(fields, field{t.Lookup(textColCtlMemory), memoryText(u.Memory, none), kittui.StyleText},
		field{t.Lookup(textCtlFSwap), memoryText(u.Swap, none), kittui.StyleText})
}

func memoryText(mem *usage.Memory, none string) string {
	if mem == nil || mem.TotalBytes == 0 {
		return none
	}
	return fmt.Sprintf("%s / %s  %d %%", humanSize(int64(mem.UsedBytes)), humanSize(int64(mem.TotalBytes)), 100*mem.UsedBytes/mem.TotalBytes)
}

func (m *Model) controlDiskLines(fs []usage.Filesystem, w int) []string {
	fields := make([]field, 0, len(fs))
	for _, f := range fs {
		text := m.text.Lookup(textNoValue)
		if f.TotalBytes > 0 {
			text = fmt.Sprintf("%s / %s  %d %%", humanSize(int64(f.UsedBytes)), humanSize(int64(f.TotalBytes)), 100*f.UsedBytes/f.TotalBytes)
		}
		fields = append(fields, field{f.Mount, text, kittui.StyleText})
	}
	return m.panelFields(fields, w)
}

// controlAlertLines lists the alerts of a host, newest first: the time and the program with its service.
func (m *Model) controlAlertLines(alerts []control.StationAlert, w int) []string {
	fields := make([]field, 0, len(alerts))
	for i := len(alerts) - 1; i >= 0; i-- {
		a := alerts[i]
		what := kittui.Escape(a.Program)
		if a.Service != "" {
			what += " (" + kittui.Escape(a.Service) + ")"
		}
		fields = append(fields, field{a.Time.In(m.loc).Format("2006-01-02 15:04:05"), what, kittui.StyleWarn})
	}
	return m.panelFields(fields, w)
}

func (m *Model) controlPairingLines(h control.HostEntry, w int) []string {
	t := m.text
	paired := t.Lookup(textNoValue)
	if !h.PairedAt.IsZero() {
		paired = h.PairedAt.In(m.loc).Format("2006-01-02 15:04:05")
	}
	group := t.Lookup(textNoValue)
	if h.Group != "" {
		group = kittui.Escape(h.Group)
	}
	address, port := t.Lookup(textNoValue), t.Lookup(textNoValue)
	if h.Address != "" {
		address, port = h.Address, fmt.Sprint(h.Port)
	}
	out := m.panelFields([]field{
		{t.Lookup(textCtlFAddress), address, kittui.StyleText}, {t.Lookup(textCtlFPort), port, kittui.StyleText},
		{t.Lookup(textCtlFRelay), m.relayWord(h.Relay), kittui.StyleText}, {t.Lookup(textCtlFRoute), m.wayWord(h.Route), kittui.StyleText},
		{t.Lookup(textCtlFKeyType), h.KeyType, kittui.StyleText}, {t.Lookup(textCtlFStation), h.StationID, kittui.StyleText},
		{t.Lookup(textCtlFRole), m.stationRoleWord(h.Role), kittui.StyleText}, {t.Lookup(textCtlFPaired), paired, kittui.StyleText},
		{t.Lookup(textCtlFGroup), group, kittui.StyleText}}, w)
	// The fingerprint is long and decides whether the key is the right one, so it wraps instead of being cut.
	out = append(out, m.line(detailIndent, kittui.StyleHint, t.Lookup(textCtlFPrint), w))
	out = append(out, m.wrapped(detailIndent, kittui.StyleText, h.Fingerprint, w)...)
	if h.KeySwapOpen {
		out = append(out, "")
		out = append(out, m.panelFields([]field{{t.Lookup(textCtlFKeySwap), t.Lookup(textCtlSwapOpen), kittui.StyleWarn}}, w)...)
		out = append(out, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textCtlSwapNote), w)...)
	}
	return out
}

// panelFields are fieldLines inside a panel, whose builders indent by detailIndent and get that much more width.
func (m *Model) panelFields(fields []field, w int) []string {
	lines := m.fieldLines(fields, w-2)
	for i := range lines {
		lines[i] = "  " + lines[i]
	}
	return lines
}
