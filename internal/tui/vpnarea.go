package tui

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/host/vpndetect"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// The tab VPN of the Network area shows the hub of the own WireGuard network, or offers to make this host the hub.
// It reads without root: the state file /etc/qhost/vpn.json, the interface and the unit. Setting up and removing run
// as root through the question of a host change, like every change of the host. The area is shown on every host,
// since the first hub is set up here.

// formVPNSetup is the form of the settings of the hub.
const formVPNSetup formKind = 915

const (
	fieldVPNDNS     = "dns"
	fieldVPNNetwork = "network"
	fieldVPNPort    = "port"
)

// vpnReadTimeout bounds one read, so a hanging systemctl never holds the interface.
const vpnReadTimeout = 10 * time.Second

// vpnRead is what one read found: the hub of the state file, whether its unit is active and its interface exists, and
// whether WireGuard is installed.
type vpnRead struct {
	hub         *vpnhub.Hub
	unitActive  bool
	ifaceUp     bool
	wireGuardOn bool
	// members, invites and membership are the rest of the state file; seen is the last contact of each member by public
	// key in unix seconds, nil without root.
	members    []vpnhub.Member
	invites    []vpnhub.Invite
	membership *vpnhub.Membership
	seen       map[string]int64
	// detected are the VPNs of the host that qhost found, whoever set them up.
	detected vpndetect.Report
}

// vpnState is what the interface knows of the hub.
type vpnState struct {
	// src reads the host; nil reads nothing, as in tests, and the tab is then shown only beside Tailscale or NetBird.
	src    func(context.Context) (vpnRead, error)
	gen    int
	loaded bool
	st     vpnRead
	// dnsSrc checks where a DNS name points; nil checks nothing, as in tests. dns is the last check.
	dnsSrc func(context.Context, string) (netshow.NameCheck, error)
	dns    vpnDNS
	// err is the last failed read; the state of the read before stays shown.
	err error
}

type vpnMsg struct {
	gen int
	st  vpnRead
	err error
}

func readVPNSystem(ctx context.Context) (vpnRead, error) {
	ctx, cancel := context.WithTimeout(ctx, vpnReadTimeout)
	defer cancel()
	st, err := vpnhub.Read(vpnhub.StatePath)
	if err != nil {
		return vpnRead{}, err
	}
	r := vpnRead{hub: st.Hub, members: st.Members, invites: st.Invites, membership: st.Membership,
		wireGuardOn: hostchange.DefaultVPNHost().WireGuardInstalled(), detected: vpndetect.Detect(ctx, vpndetect.System(os.Geteuid() == 0))}
	if st.Hub == nil && st.Membership == nil {
		return r, nil
	}
	if st.Hub != nil && os.Geteuid() == 0 {
		r.seen = vpnhub.LatestHandshakes(ctx)
	}
	if sv, err := (hostservices.Reader{}).Show(ctx, vpnhub.Unit); err == nil {
		r.unitActive = sv.Active == "active"
	}
	_, ifaceErr := os.Stat("/sys/class/net/" + vpnhub.Interface)
	r.ifaceUp = ifaceErr == nil
	return r, nil
}

func (m *Model) vpnShown() bool { return m.ts.vpn.src != nil }

// readVPN reads the hub off the event loop; an older read that arrives late is dropped.
func (m *Model) readVPN() tea.Cmd {
	src, ctx := m.ts.vpn.src, m.ctx
	if src == nil {
		return nil
	}
	m.ts.vpn.gen++
	gen := m.ts.vpn.gen
	return func() tea.Msg {
		st, err := src(ctx)
		return vpnMsg{gen, st, err}
	}
}

func (msg vpnMsg) applyTo(m *Model) {
	if msg.gen != m.ts.vpn.gen {
		return
	}
	if msg.err != nil {
		m.ts.vpn.err = msg.err
		return
	}
	m.ts.vpn.st, m.ts.vpn.loaded, m.ts.vpn.err = msg.st, true, nil
}

// vpnPanel is the panels of the tab: the hub and its members, or the membership of a host that joined a hub.
func (m *Model) vpnPanel(width int) []string {
	if s := m.ts.vpn.st; m.ts.vpn.loaded && s.hub == nil && s.membership != nil {
		return m.vpnMemberPanel(width)
	}
	lines := m.vpnHubPanel(width)
	if m.ts.vpn.loaded && m.ts.vpn.st.hub != nil {
		lines = append(append(lines, ""), m.vpnMembersPanel(width)...)
		lines = append(append(lines, ""), m.vpnMovePanel(width)...)
	}
	if found := m.vpnFoundPanel(width); len(found) > 0 {
		lines = append(append(lines, ""), found...)
	}
	return lines
}

// vpnHubPanel is the panel of the hub: its state, what it means and what qhost sees.
func (m *Model) vpnHubPanel(width int) []string {
	t, s := m.text, m.ts.vpn.st
	state, body := textVPNStOff, textVPNOff
	switch {
	case !m.ts.vpn.loaded:
		state, body = textVPNReading, textVPNReading
	case s.hub != nil && s.unitActive && s.ifaceUp:
		state, body = textVPNStRunning, textVPNRunning
	case s.hub != nil:
		state, body = textVPNStDown, textVPNDown
	}
	return m.framed(t.Lookup(textVPNHub), t.Lookup(state), width, 0, func(w int) []string {
		out := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(body), w)
		if h := s.hub; m.ts.vpn.loaded && h != nil {
			iface := t.Lookup(textVPNIfaceMissing)
			if s.ifaceUp {
				iface = t.Lookup(textVPNIfaceUp)
			}
			rows := []string{t.Lookup(textVPNDNSName) + ": " + kittui.Escape(h.DNSName), t.Lookup(textNetNetwork) + ": " + h.Network,
				t.Lookup(textVPNHubAddress) + ": " + h.Address, t.Lookup(textVPNPort) + ": " + strconv.Itoa(h.Port),
				t.Lookup(textVPNInterface) + ": " + h.Interface + " (" + iface + ")"}
			out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleText, strings.Join(rows, "\n"), w)...)
		}
		if m.ts.vpn.err != nil {
			out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textVPNReadFailed), w)...)
		}
		return out
	})
}

// vpnHubKnown says the hub state was read, so the page can offer its change.
func (m *Model) vpnHubKnown() bool { return m.vpnShown() && m.ts.vpn.loaded }

func (m *Model) vpnHints() []kittui.Hint {
	st := m.ts.vpn.st
	switch {
	case !m.vpnHubKnown():
		return nil
	case st.hub == nil && st.membership != nil && st.membership.TakenOver():
		return nil
	case st.hub == nil && st.membership != nil:
		return []kittui.Hint{{Action: actCopy, Label: textKeyVPNCopyAnswer, Priority: 3}}
	case st.hub == nil:
		h := []kittui.Hint{{Action: actAdd, Label: textKeyVPNSetup, Priority: 3}, {Action: actVPNJoin, Label: textKeyVPNJoin, Priority: 3},
			{Action: actVPNImport, Label: textKeyVPNImport, Priority: 4}}
		if len(st.takeOverCandidates()) > 0 {
			h = append(h, kittui.Hint{Action: actVPNTakeOver, Label: textKeyVPNTakeOver, Priority: 3})
		}
		return h
	}
	return m.vpnHubHints()
}

func (m *Model) vpnFooter(common, nav []kittui.Hint) []kittui.Hint {
	return append(append(m.vpnHints(), common...), nav...)
}

func (m *Model) vpnBarActions() []kittui.BarAction {
	var out []kittui.BarAction
	for _, h := range m.vpnHints() {
		if h.Action == actRemove {
			out = append(out, kittui.BarAction{Action: h.Action, Label: h.Label, Kind: kittui.ButtonDanger})
			continue
		}
		out = append(out, barButton(h.Action, h.Label))
	}
	return out
}

// vpnAction runs a key of the tab; handled is false for a key it has no action for.
func (m *Model) vpnAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	if !m.vpnHubKnown() {
		return nil, false
	}
	switch {
	case id == actAdd && m.ts.vpn.st.hub == nil:
		return m.openForm(m.vpnSetupForm()), true
	case id == actRemove && m.ts.vpn.st.hub != nil:
		t := m.text
		m.askHost(hostAsk{id: hostchange.ActionVPNHubRemove, danger: true,
			question: t.Lookup(textAskVPNRemove, kittui.Escape(m.ts.vpn.st.hub.DNSName)), final: t.Lookup(textWhatVPNRemove),
			then: func(bool) tea.Cmd { return m.readVPN() }}, nil)
		return nil, true
	}
	if cmd, ok := m.vpnMoveAction(id); ok {
		return cmd, true
	}
	return m.vpnMemberAction(id)
}

func (m *Model) vpnSetupForm() *settingsForm {
	f := m.newSettingsForm(formVPNSetup, textTitleVPNSetup, []kittui.FormField{
		textField(fieldVPNDNS, textFieldVPNDNS, textHintVPNDNS, ""),
		textField(fieldVPNNetwork, textFieldVPNNetwork, textHintVPNNetwork, vpnhub.DefaultNetwork),
		textField(fieldVPNPort, textFieldVPNPort, textHintVPNPort, strconv.Itoa(vpnhub.DefaultPort)),
	})
	if f != nil {
		f.form.SetLead(textLeadVPNSetup)
	}
	return f
}

// submitVPNSetup checks the settings the way the action does, each problem at its field, then asks for the change. A
// host without WireGuard installs it first, in the same question.
func (m *Model) submitVPNSetup(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	dns, network, port := strings.TrimSpace(v[fieldVPNDNS].Text), strings.TrimSpace(v[fieldVPNNetwork].Text), strings.TrimSpace(v[fieldVPNPort].Text)
	problem := func(field string, err error) tea.Cmd {
		f.problems(kittui.FormProblem{Field: kittui.FieldID(field), Cause: err.Error(), NextStep: m.text.Lookup(textFormFix)})
		return nil
	}
	if _, err := vpnhub.CheckDNSName(dns); err != nil {
		return problem(fieldVPNDNS, err)
	}
	if network != "" {
		if _, err := vpnhub.CheckNetwork(network); err != nil {
			return problem(fieldVPNNetwork, err)
		}
	}
	s, err := vpnhub.ParseSettings(dns, network, port)
	if err != nil {
		return problem(fieldVPNPort, err)
	}
	t := m.text
	setup := hostAsk{id: hostchange.ActionVPNHubSetup, args: hostchange.VPNHubSetupArgs(s), then: func(bool) tea.Cmd { return m.readVPN() },
		question: t.Lookup(textAskVPNSetup, kittui.Escape(s.DNSName), s.Network.String(), strconv.Itoa(s.Port))}
	return m.askWithWireGuard(f, setup, t.Lookup(textAskVPNSetupWG, kittui.Escape(s.DNSName), s.Network.String(), strconv.Itoa(s.Port)))
}

// askWithWireGuard asks for the change setup; a host without WireGuard installs it first, in the same question, which
// installQuestion words.
func (m *Model) askWithWireGuard(f *settingsForm, setup hostAsk, installQuestion string) tea.Cmd {
	t := m.text
	if m.ts.vpn.st.wireGuardOn {
		if m.askHost(setup, f) {
			m.dropForm()
		}
		return nil
	}
	install := hostAsk{id: hostchange.ActionRecipeInstall, args: []string{recipes.WireGuardRecipeName}, next: &setup,
		then: func(bool) tea.Cmd { return m.readVPN() }, question: installQuestion, mask: append([][]byte{setup.secret}, setup.mask...)}
	first, refusal := m.planHost(install)
	second, refusal2 := m.planHost(setup)
	if refusal == "" {
		refusal = refusal2
	}
	if refusal != "" {
		install.wipe()
		f.problem(refusal, t.Lookup(textFormFix))
		return nil
	}
	first.commands = append(first.commands, second.commands...)
	first.ask.lead = []kittui.DialogLine{{Text: t.Lookup(textLeadVPNInstall), Style: kittui.StyleHint}}
	m.confirmHost(first)
	if m.modal != nil {
		m.dropForm()
	}
	return nil
}
