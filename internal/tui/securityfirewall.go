package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// firewallArgs are the arguments of the public command that reads the rules with sudo.
var firewallArgs = []string{"host", "firewall", "--output", "json"}

// firewallReadTimeout is how long the read of the host may take.
const firewallReadTimeout = 20 * time.Second

// firewallState is what the Firewall page holds: the report, once read. src reads what the user the interface runs
// as can see; nil reads nothing, as in tests.
type firewallState struct {
	src func(context.Context, Backend) firewall.Report
	// takeSrc reads the takeover of the report as root; nil reads none, as in tests.
	takeSrc func(context.Context, firewall.Report) *hostfirewall.Takeover
	rep     firewall.Report
	// take is how the firewall of another tool would be taken over, once read as root; nil where there is none.
	take    *hostfirewall.Takeover
	read    bool
	reading bool
}

type firewallMsg struct {
	rep  firewall.Report
	take *hostfirewall.Takeover
}

func (msg firewallMsg) applyTo(m *Model) {
	m.sec.fw.rep, m.sec.fw.take, m.sec.fw.read, m.sec.fw.reading = msg.rep, msg.take, true, false
}

// readFirewallSystem reads the firewall and the ports in this process, as 'qhost host firewall' does: with root it
// reads the rules too, without it the verdict of every port is unknown. The containers come from the deploy services
// through the backend; what cannot be asked is a note, not a failure.
func readFirewallSystem(ctx context.Context, b Backend) firewall.Report {
	ctx, cancel := context.WithTimeout(ctx, firewallReadTimeout)
	defer cancel()
	containers, notes := firewallContainers(ctx, b)
	r := firewall.Read(ctx, firewall.SystemEnv(), containers)
	r.AddNotes(notes...)
	return r
}

func firewallContainers(ctx context.Context, b Backend) ([]firewall.Container, []firewall.Note) {
	list, err := b.Containers(ctx)
	if err != nil {
		return nil, []firewall.Note{{Code: firewall.NoteNoServices, Args: []string{err.Error()}}}
	}
	var out []firewall.Container
	var notes []firewall.Note
	for _, n := range list.NotChecked {
		notes = append(notes, firewall.Note{Code: firewall.NoteEngineFailed, Args: []string{n.Engine, n.Reason}})
	}
	for _, g := range list.Groups {
		for _, c := range g.Containers {
			if c.State == control.ContainerStopped {
				continue
			}
			d, err := b.Container(WithEngine(ctx, g.Engine), c.Name)
			if err != nil {
				notes = append(notes, firewall.Note{Code: firewall.NotePortsFailed, Args: []string{c.Name, err.Error()}})
				continue
			}
			out = append(out, firewall.Container{Engine: g.Engine, Name: c.Name, Ports: d.Ports})
		}
	}
	return out, append(notes, firewall.Note{Code: firewall.NoteBareEngines})
}

// showFirewall reads the page when it opens and nothing was read yet.
func (m *Model) showFirewall() tea.Cmd {
	if m.bansShown() {
		return m.showBans()
	}
	if m.sec.fw.read {
		return nil
	}
	return m.readFirewall()
}

// readFirewall reads what this user can see, off the event loop.
func (m *Model) readFirewall() tea.Cmd {
	s := &m.sec.fw
	if s.src == nil || s.reading {
		return nil
	}
	s.reading = true
	src, takeSrc, ctx, b, root := s.src, s.takeSrc, m.ctx, m.backend, m.euid() == 0
	return func() tea.Msg {
		msg := firewallMsg{rep: src(ctx, b)}
		if root && takeSrc != nil {
			msg.take = takeSrc(ctx, msg.rep)
		}
		return msg
	}
}

// reloadFirewall reads the report again: as root in this process, otherwise with the rules, after the question that
// shows the exact sudo command.
func (m *Model) reloadFirewall() tea.Cmd {
	if m.euid() == 0 {
		return m.readFirewall()
	}
	t := m.text
	m.askSudo(sudoAsk{title: textTitleReadRoot, question: t.Lookup(textAskFirewall), consequence: t.Lookup(textWhatFirewall),
		args: firewallArgs,
		done: func(r sudoRun) tea.Cmd {
			if !m.setFirewallRead(r) {
				m.failure = t.Lookup(kittui.TextError, r.problem)
			}
			return nil
		}})
	return nil
}

// setFirewallRead takes the report, and the takeover where there is one, from the output of 'host firewall'.
func (m *Model) setFirewallRead(r sudoRun) bool {
	var rep firewall.Report
	var more struct {
		Takeover *hostfirewall.Takeover `json:"takeover"`
	}
	if !r.decode(&rep) || rep.Kind == "" {
		return false
	}
	r.decode(&more)
	m.sec.fw.rep, m.sec.fw.take, m.sec.fw.read = rep, more.Takeover, true
	return true
}

// firewallView draws what the firewall is, who leads it and the ports that can be reached.
func (m *Model) firewallView(width, height int) string {
	if m.bansShown() {
		return m.bansView(width, height)
	}
	t, s := m.text, m.sec.fw
	state, style := t.Lookup(textSecNotRead), kittui.StyleWarn
	switch {
	case s.reading:
		state = t.Lookup(textSecReading)
	case s.read:
		state, style = t.Lookup(textFwKind+kittui.TextID(s.rep.Kind)), kittui.StyleText
	}
	var lines []string
	if !s.read {
		lines = m.framed(t.Lookup(textPageFirewall), state, width, 0, func(int) []string {
			return m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textFwNotRead), width)
		})
		return strings.Join(lines[:min(len(lines), height)], "\n")
	}
	r := s.rep
	rows := [][2]string{
		{t.Lookup(textFwFirewall), t.Lookup(textFwKind + kittui.TextID(r.Kind))},
		{t.Lookup(textFwControl), t.Lookup(textFwControlPrefix + kittui.TextID(r.Control))},
		{t.Lookup(textFwRules), t.Lookup(textFwRulesPrefix + kittui.TextID(r.Rules))},
		{t.Lookup(textFwDocker), dockerBackend(t, r.DockerBackend)},
	}
	rows = append(rows, m.containersRow()...)
	lines = m.framed(t.Lookup(textPageFirewall), state, width, 0, func(int) []string {
		var out []string
		for _, row := range rows {
			out = append(out, strings.Repeat(" ", detailIndent)+kittui.Escape(row[0])+": "+m.styles.Render(style, kittui.Escape(row[1])))
		}
		return out
	})
	for _, n := range r.Items {
		if n.Code != firewall.NoteNeedsRoot {
			lines = append(lines, m.wrapped(detailMargin, kittui.StyleHint, m.noteText(n), width)...)
		}
	}
	lines = append(lines, m.containersLines(width)...)
	lines = append(lines, m.takeoverLines(width)...)
	switch {
	case m.reasonsKept():
		lines = append(lines, m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textFwReadsOnlyRules), width)...)
	case m.enableOffered():
		lines = append(lines, m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textFwCanEnable, r.CanEnable), width)...)
	case !m.firewallLed():
		lines = append(lines, m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textFwCannotChange), width)...)
	}
	if r.Rules == firewall.RulesNeedRoot {
		lines = append(lines, m.wrapped(detailMargin, kittui.StyleWarn, t.Lookup(textFwNeedRoot), width)...)
	}
	room := max(height-len(lines)-3, 1)
	lines = append(lines, m.framed(t.Lookup(textFwPorts), fmt.Sprint(len(r.Ports)), width, 0, func(w int) []string {
		return m.portLines(r.Ports, w, room)
	})...)
	return strings.Join(lines[:min(len(lines), height)], "\n")
}

// noteText is a note in the language of the interface; a code this version does not know shows its English text.
func (m *Model) noteText(n firewall.Note) string {
	id := textFwNote + kittui.TextID(n.Code)
	if _, ok := m.text.Find(id); !ok {
		return n.Text()
	}
	args := make([]any, len(n.Args))
	for i, a := range n.Args {
		args[i] = a
	}
	return m.text.Lookup(id, args...)
}

func dockerBackend(t kittui.Translator, backend string) string {
	if backend == "" {
		return t.Lookup(textFwNoDocker)
	}
	return backend
}

// portLines are the ports as columns: port and protocol, address, origin and what the firewall does with it. More
// ports than room end in a line that says how many are left; the command lists all of them.
func (m *Model) portLines(ports []firewall.Port, width, room int) []string {
	t := m.text
	if len(ports) == 0 {
		return m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textFwNoPorts), width)
	}
	shown := ports
	if len(ports) > room {
		shown = ports[:max(room-1, 0)]
	}
	out := make([]string, 0, len(shown)+1)
	for _, p := range shown {
		origin := t.Lookup(textFwOriginHost, kittui.Escape(p.Service+" ("+p.User+")"))
		if p.Service == "" {
			origin = t.Lookup(textFwOriginHostUser, kittui.Escape(p.User))
		}
		switch p.Origin {
		case firewall.OriginContainer:
			origin = t.Lookup(textFwOriginContainer, kittui.Escape(p.Container), kittui.Escape(p.Engine))
		case firewall.OriginFirewall:
			origin = t.Lookup(textFwOriginFirewall)
		}
		style := kittui.StyleText
		if p.Reach == firewall.ReachUnknown {
			style = kittui.StyleHint
		}
		row := fmt.Sprintf("%-9s %-15s %s  ", fmt.Sprintf("%d/%s", p.Port, p.Protocol), kittui.Escape(p.Address), origin)
		row += m.styles.Render(style, t.Lookup(textFwReach+kittui.TextID(p.Reach)))
		if p.Reason != "" {
			row += "  " + m.styles.Render(kittui.StyleHint, t.Lookup(textFwWhy, kittui.Escape(p.Reason)))
		}
		out = append(out, strings.Repeat(" ", detailIndent)+row)
	}
	if len(shown) < len(ports) {
		out = append(out, strings.Repeat(" ", detailIndent)+m.styles.Render(kittui.StyleHint, t.Lookup(textFwMore, len(ports)-len(shown))))
	}
	return out
}
