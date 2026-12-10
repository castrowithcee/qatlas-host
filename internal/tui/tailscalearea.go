package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// areaNetwork shows the hub of the own WireGuard network and the VPN clients on this host. It appears once the hub can
// be read or a client is found; the sign-in of a client is the command named on the page. It stands between Host and
// Deployment.
const areaNetwork kittui.AreaID = "network"

// tailscaleReadTimeout bounds one read, so a client that hangs never holds the interface.
const tailscaleReadTimeout = 10 * time.Second

// tailscaleState is what the interface knows of Tailscale. The area stays hidden until a read has worked and found a
// client of Tailscale or of NetBird.
type tailscaleState struct {
	// src reads the client; nil reads nothing, as in tests.
	src     func(context.Context) (recipe.TailscaleStatus, error)
	reading bool
	loaded  bool
	st      recipe.TailscaleStatus
	// err is the last failed read; the state of the read before stays shown.
	err error
	// vpn is the hub of the own WireGuard network, the first panel of the same page.
	vpn vpnState
	// nw is the tab Addresses of the same area.
	nw netShowState
}

type tailscaleMsg struct {
	st  recipe.TailscaleStatus
	err error
}

// readTailscaleSystem asks the client without root, as 'tailscale status' does for every user.
func readTailscaleSystem(ctx context.Context) (recipe.TailscaleStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, tailscaleReadTimeout)
	defer cancel()
	return recipe.ReadTailscale(ctx, pkgmgr.SystemEnv().Run)
}

// readTailscale reads the clients of the Network area, Tailscale and NetBird, off the event loop; each stays idle where
// no source is set or a read is under way.
func (m *Model) readTailscale() tea.Cmd {
	return tea.Batch(m.readTailscaleOnly(), m.readNetbird(), m.readVPN())
}

func (m *Model) readTailscaleOnly() tea.Cmd {
	src, ctx := m.ts.src, m.ctx
	if src == nil || m.ts.reading {
		return nil
	}
	m.ts.reading = true
	return func() tea.Msg {
		st, err := src(ctx)
		return tailscaleMsg{st, err}
	}
}

func (msg tailscaleMsg) applyTo(m *Model) {
	m.ts.reading = false
	if msg.err != nil {
		m.ts.err = msg.err
		return
	}
	m.ts.st, m.ts.loaded, m.ts.err = msg.st, true, nil
	if m.areaHidden(m.area) {
		m.area, m.ov.from = areaOverview, ""
	}
}

// tailscaleShown reports whether Tailscale is on the host.
func (m *Model) tailscaleShown() bool {
	return m.ts.loaded && m.ts.st.State != recipe.TailscaleNotInstalled
}

var tailscaleStateTexts = map[recipe.TailscaleState][2]kittui.TextID{
	recipe.TailscaleNotRunning:    {textNetStNotRunning, textNetNotRunning},
	recipe.TailscaleNeedsLogin:    {textNetStNeedsLogin, textNetNeedsLogin},
	recipe.TailscaleNeedsApproval: {textNetStNeedsApproval, textNetNeedsApproval},
	recipe.TailscaleStopped:       {textNetStStopped, textNetStopped},
	recipe.TailscaleStarting:      {textNetStStarting, textNetStarting},
	recipe.TailscaleConnected:     {textNetStConnected, textNetConnected},
	recipe.TailscaleUnknown:       {textNetStUnknown, textNetUnknown},
}

// tailscaleView draws the tab VPN of the Network page: the panel of the own hub, then a panel for each client the host
// has, Tailscale first. It keeps the name of the first panel because the area calls it by that name.
func (m *Model) tailscaleView(width, height int) string {
	var lines []string
	if m.vpnShown() {
		lines = m.vpnPanel(width)
	}
	if m.tailscaleShown() {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, m.tailscalePanel(width)...)
	}
	if m.netbirdShown() {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, m.netbirdPanel(width)...)
	}
	return strings.Join(lines[:min(len(lines), height)], "\n")
}

// tailscalePanel is the panel with the state of Tailscale, what it means and what the client reports.
func (m *Model) tailscalePanel(width int) []string {
	t, s := m.text, m.ts.st
	ids := tailscaleStateTexts[s.State]
	lines := m.framed(t.Lookup(textNetTailscale), t.Lookup(ids[0]), width, 0, func(w int) []string {
		out := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(ids[1]), w)
		var rows []string
		add := func(label kittui.TextID, value string) {
			if value != "" {
				rows = append(rows, t.Lookup(label)+": "+value)
			}
		}
		add(textNetName, s.Name)
		add(textNetNetwork, s.Network)
		addrs := make([]string, len(s.Addresses))
		for i, a := range s.Addresses {
			addrs[i] = a.String()
		}
		add(textNetAddresses, strings.Join(addrs, ", "))
		add(textNetVersion, s.Version)
		if len(rows) > 0 {
			out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleText, strings.Join(rows, "\n"), w)...)
		}
		if m.ts.err != nil {
			out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textNetReadFailed), w)...)
		}
		return out
	})
	return lines
}
