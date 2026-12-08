package tui

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

func hasArea(m *Model) bool { return slices.Contains(areaIDs(m), areaNetwork) }

func TestNetworkAreaAppearsOnlyWithTailscale(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	if hasArea(m) {
		t.Fatal("the area is shown before anything was read")
	}
	tailscaleMsg{st: recipe.TailscaleStatus{State: recipe.TailscaleNotInstalled}}.applyTo(m)
	if hasArea(m) {
		t.Fatal("the area is shown for a host without Tailscale")
	}
	tailscaleMsg{err: errors.New("boom")}.applyTo(m)
	if hasArea(m) {
		t.Fatal("the area is shown after a failed first read")
	}
	tailscaleMsg{st: recipe.TailscaleStatus{State: recipe.TailscaleNeedsLogin}}.applyTo(m)
	if !hasArea(m) {
		t.Fatal("the area is hidden for a host with Tailscale")
	}
	contains(t, m, "Network")
}

func TestNetworkAreaSaysEachStateInBothLanguages(t *testing.T) {
	cases := []struct {
		st      recipe.TailscaleState
		en, de  string
		enState string
	}{
		{recipe.TailscaleNotRunning, "systemctl start tailscaled", "systemctl start tailscaled", "not running"},
		{recipe.TailscaleNeedsLogin, "sudo qhost software configure tailscale --secrets-stdin", "sudo qhost software configure tailscale --secrets-stdin", "not signed in"},
		{recipe.TailscaleNeedsApproval, "admin of the network has to approve", "Admin des Netzes muss ihn freigeben", "waiting for approval"},
		{recipe.TailscaleStopped, "tailscale up", "tailscale up", "switched off"},
		{recipe.TailscaleStarting, "is starting", "startet", "starting"},
		{recipe.TailscaleConnected, "is connected to its private network", "mit seinem privaten Netz verbunden", "connected"},
		{recipe.TailscaleUnknown, "tailscale status", "tailscale status", "unknown state"},
	}
	for _, c := range cases {
		for lang, want := range map[i18n.Lang]string{i18n.English: c.en, i18n.German: c.de} {
			m := newTestModel(t, lang, demoBackend(), 140, 40)
			tailscaleMsg{st: recipe.TailscaleStatus{State: c.st}}.applyTo(m)
			m.enter(areaNetwork)
			if !strings.Contains(m.render(), want) {
				t.Errorf("%s %s: the screen lacks %q:\n%s", c.st, lang, want, m.render())
			}
		}
		m := newTestModel(t, i18n.English, demoBackend(), 140, 40)
		tailscaleMsg{st: recipe.TailscaleStatus{State: c.st}}.applyTo(m)
		m.enter(areaNetwork)
		contains(t, m, c.enState)
	}
}

func TestNetworkAreaShowsWhatTheClientReportsEscaped(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), 140, 40)
	tailscaleMsg{st: recipe.TailscaleStatus{State: recipe.TailscaleConnected, Name: "host-1.example.ts.net\x1b[31m",
		Network: "example.ts.net", Version: "1.0.0-e2e",
		Addresses: []netip.Addr{netip.MustParseAddr("100.64.0.1"), netip.MustParseAddr("fd7a:115c:a1e0::1")}}}.applyTo(m)
	m.enter(areaNetwork)
	screen := m.render()
	for _, want := range []string{"host-1.example.ts.net", "example.ts.net", "100.64.0.1, fd7a:115c:a1e0::1", "1.0.0-e2e"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the screen lacks %q:\n%s", want, screen)
		}
	}
	if strings.Contains(screen, "\x1b[31m") {
		t.Fatalf("a control sequence of the client reached the screen:\n%q", screen)
	}
}

func TestNetworkAreaKeepsLastValuesOnFailedReadAndLeavesWhenClientGoes(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), 140, 40)
	tailscaleMsg{st: recipe.TailscaleStatus{State: recipe.TailscaleConnected, Name: "host-1.example.ts.net"}}.applyTo(m)
	m.enter(areaNetwork)
	tailscaleMsg{err: errors.New("boom")}.applyTo(m)
	contains(t, m, "host-1.example.ts.net", "could not be read just now")
	tailscaleMsg{st: recipe.TailscaleStatus{State: recipe.TailscaleNotInstalled}}.applyTo(m)
	if m.area != areaOverview || hasArea(m) {
		t.Fatalf("area %q, shown %v", m.area, areaIDs(m))
	}
}
