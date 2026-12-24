package tui

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

func TestNetbirdPanelAppearsOnlyWithTheClient(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	netbirdMsg{st: recipe.NetbirdStatus{State: recipe.NetbirdAbsent}}.applyTo(m)
	if m.netbirdShown() {
		t.Fatal("the panel is shown for a host without NetBird")
	}
	netbirdMsg{st: recipe.NetbirdStatus{State: recipe.NetbirdWaiting, Led: true}}.applyTo(m)
	if !m.netbirdShown() || !hasArea(m) {
		t.Fatal("the panel is hidden for a host with NetBird")
	}
	contains(t, m, "Network")
}

func TestNetbirdPanelSaysEachStateInBothLanguages(t *testing.T) {
	addr := []netip.Addr{netip.MustParseAddr("100.64.0.7")}
	cases := []struct {
		name   string
		st     recipe.NetbirdStatus
		en, de string
	}{
		{"waiting", recipe.NetbirdStatus{State: recipe.NetbirdWaiting, Led: true, Server: "https://netbird.example.org"},
			"sudo qhost software configure netbird --secrets-stdin", "sudo qhost software configure netbird --secrets-stdin"},
		{"connected", recipe.NetbirdStatus{State: recipe.NetbirdConnected, Led: true, Addresses: addr},
			"connected to its NetBird network", "mit seinem NetBird-Netz verbunden"},
		{"there before", recipe.NetbirdStatus{State: recipe.NetbirdConnected, Addresses: addr},
			"Qatlas Host did not set it up", "Qatlas Host hat es nicht eingerichtet"},
	}
	for _, c := range cases {
		for lang, want := range map[i18n.Lang]string{i18n.English: c.en, i18n.German: c.de} {
			m := newTestModel(t, lang, demoBackend(), 140, 50)
			netbirdMsg{st: c.st}.applyTo(m)
			m.enter(areaNetwork)
			screen := m.render()
			if !strings.Contains(screen, want) || !strings.Contains(screen, "NetBird") {
				t.Errorf("%s %s: the screen lacks %q:\n%s", c.name, lang, want, screen)
			}
			if c.st.Server != "" && !strings.Contains(screen, c.st.Server) {
				t.Errorf("%s %s: the management server is not shown", c.name, lang)
			}
			if len(c.st.Addresses) > 0 && !strings.Contains(screen, "100.64.0.7") {
				t.Errorf("%s %s: the address is not shown", c.name, lang)
			}
		}
	}
}

func TestNetworkAreaShowsTailscaleAndNetbirdSideBySide(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), 140, 60)
	tailscaleMsg{st: recipe.TailscaleStatus{State: recipe.TailscaleNeedsLogin}}.applyTo(m)
	netbirdMsg{st: recipe.NetbirdStatus{State: recipe.NetbirdWaiting, Led: true}}.applyTo(m)
	m.enter(areaNetwork)
	contains(t, m, "Tailscale", "has not joined a network yet", "NetBird", "not connected")
	// NetBird going away leaves Tailscale's panel and the area
	netbirdMsg{st: recipe.NetbirdStatus{State: recipe.NetbirdAbsent}}.applyTo(m)
	if !hasArea(m) || strings.Contains(m.render(), "not connected") {
		t.Fatal("the NetBird panel stayed or took the area with it")
	}
}
