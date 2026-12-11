package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
)

// The check of the DNS name of the hub against this host, shown in the panel of the moving. It reads nothing but the
// DNS and the addresses of this host; the public address is asked only where an admin turned that on. It runs on a key
// and once after an import, never on its own, so that the page does not send a lookup every few seconds.

// vpnDNS is the last check of the DNS name; the check of another name is not shown.
type vpnDNS struct {
	gen   int
	busy  bool
	name  string
	check netshow.NameCheck
	have  bool
	err   error
}

type vpnDNSMsg struct {
	gen   int
	name  string
	check netshow.NameCheck
	err   error
}

// checkVPNDNS checks where name points, off the event loop.
func (m *Model) checkVPNDNS(name string) tea.Cmd {
	src, ctx := m.ts.vpn.dnsSrc, m.ctx
	if src == nil {
		return nil
	}
	d := &m.ts.vpn.dns
	d.gen++
	d.busy, d.name, d.have, d.err = true, name, false, nil
	gen := d.gen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, vpnReadTimeout)
		defer cancel()
		c, err := src(ctx, name)
		return vpnDNSMsg{gen, name, c, err}
	}
}

func (msg vpnDNSMsg) applyTo(m *Model) {
	d := &m.ts.vpn.dns
	if msg.gen != d.gen {
		return
	}
	d.busy, d.check, d.have, d.err = false, msg.check, msg.err == nil, msg.err
}

// vpnMovePanel is the panel of the moving: the steps and the answer of the last check of the DNS name of this hub.
func (m *Model) vpnMovePanel(width int) []string {
	t, d := m.text, m.ts.vpn.dns
	h := m.ts.vpn.st.hub
	shown := d.name == h.DNSName
	note := t.Lookup(textVPNDNSUnchecked)
	switch {
	case shown && d.busy:
		note = t.Lookup(textVPNDNSBusy)
	case shown && d.have:
		note = t.Lookup(vpnDNSNotes[d.check.State])
	case shown && d.err != nil:
		note = t.Lookup(textNSDNSFailed)
	}
	return m.framed(t.Lookup(textVPNMove), note, width, 0, func(w int) []string {
		out := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textVPNMoveText), w)
		if !shown {
			return out
		}
		switch {
		case d.err != nil:
			out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textVPNDNSErr, kittui.Escape(d.err.Error())), w)...)
		case d.have:
			out = append(append(out, ""), m.vpnDNSAnswer(d.check, w)...)
		}
		return out
	})
}

var vpnDNSNotes = map[netshow.DNSState]kittui.TextID{
	netshow.DNSHere: textNSDNSHere, netshow.DNSElsewhere: textNSDNSElsewhere, netshow.DNSNone: textNSDNSNone, netshow.DNSFailed: textNSDNSFailed,
}

// vpnDNSAnswer says what the check found and what it means for the moving, and what could make it better.
func (m *Model) vpnDNSAnswer(c netshow.NameCheck, w int) []string {
	t, name := m.text, kittui.Escape(c.Name)
	var text string
	switch c.State {
	case netshow.DNSHere:
		text = t.Lookup(textVPNDNSHere, name)
	case netshow.DNSElsewhere:
		addrs := make([]string, len(c.Addrs))
		for i, a := range c.Addrs {
			addrs[i] = a.String()
		}
		text = t.Lookup(textVPNDNSElsewhere, name, strings.Join(addrs, ", "))
	case netshow.DNSFailed:
		text = t.Lookup(textVPNDNSFailed, name)
	default:
		text = t.Lookup(textVPNDNSNone, name)
	}
	out := m.wrapped(detailIndent, kittui.StyleText, text, w)
	switch {
	case c.Public.Enabled && c.Public.Err != "":
		out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textVPNDNSHintFail, kittui.Escape(c.Public.Err)), w)...)
	case !c.Public.Enabled && c.State != netshow.DNSHere:
		out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textVPNDNSHintNAT, netshow.PublicOnCommand), w)...)
	}
	return out
}

func checkNameSystem(ctx context.Context, name string) (netshow.NameCheck, error) {
	return netshow.System().CheckName(ctx, name)
}
