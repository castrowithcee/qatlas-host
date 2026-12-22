package hostchange

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

func inRange(ports []string, entry string) bool {
	port, proto, _ := hostfirewall.FirewalldPort(entry)
	return hostfirewall.FirewalldInRange(ports, port, proto)
}

func TestFirewalldRefusesAPortInARange(t *testing.T) {
	const span = "6000-6010/udp"
	runtime, permanent := span+" in the running firewall", span+" in the permanent configuration"
	for name, tc := range map[string]struct {
		layers    []string
		want, not string
	}{
		"both":      {[]string{layerRuntime, layerPermanent}, runtime + ", " + permanent, "-"},
		"runtime":   {[]string{layerRuntime}, runtime, permanent},
		"permanent": {[]string{layerPermanent}, permanent, runtime},
	} {
		for action, args := range map[string][]string{ActionFirewallOpen: {"6005", "udp", "demo"}, ActionFirewallClose: {"6005", "udp"}} {
			t.Run(name+" "+action, func(t *testing.T) {
				w, r := newFirewalldFixture(t)
				for _, l := range tc.layers {
					w.firewalld.ports[l] = append(w.firewalld.ports[l], span)
				}
				_, err := r.Apply(t.Context(), action, args, nil)
				var ref *RefusedError
				if !errors.As(err, &ref) || !strings.Contains(ref.Msg, tc.want) || tc.not != "-" && strings.Contains(ref.Msg, tc.not) {
					t.Errorf("got %v, want a refusal with %q", err, tc.want)
				}
				if w.firewalld.changes != 0 || len(w.calls) != 0 {
					t.Errorf("nothing may run: %v", w.calls)
				}
			})
		}
	}
}

// The other protocol and the ports beside the range are no part of it.
func TestFirewalldOpensAPortBesideARange(t *testing.T) {
	w, r := newFirewalldFixture(t)
	w.firewalld.ports[layerRuntime] = append(w.firewalld.ports[layerRuntime], "6000-6010/udp")
	for _, args := range [][]string{{"6005", "tcp", "demo"}, {"6011", "udp", "demo"}} {
		applyOK(t, r, ActionFirewallOpen, args...)
	}
}

func TestFirewalldUndoNeverSplitsARange(t *testing.T) {
	for _, closed := range []bool{false, true} {
		w, r := newFirewalldFixture(t)
		e := applyOK(t, r, ActionFirewallOpen, "6005", "udp", "demo")
		if closed {
			e = applyOK(t, r, ActionFirewallClose, "6005", "udp")
		}
		// An admin opens the range afterwards, into which firewalld takes the port.
		w.firewalld.ports[layerPermanent] = []string{"2222/tcp", "6000-6010/udp"}
		changes := w.firewalld.changes
		before := maps.Clone(w.firewalld.ports)
		var ref *RefusedError
		if _, err := r.Undo(t.Context(), e.ID); !errors.As(err, &ref) || !strings.Contains(ref.Msg, "6000-6010/udp") {
			t.Errorf("closed %v: got %v, want a refusal", closed, err)
		}
		if w.firewalld.changes != changes || !maps.EqualFunc(before, w.firewalld.ports, slices.Equal[[]string]) {
			t.Errorf("closed %v: firewalld was changed: %v", closed, w.firewalld.ports)
		}
	}
}

// An opening that changed one configuration is taken back there although the other has a range since.
func TestFirewalldUndoLooksAtTheConfigurationsItChanged(t *testing.T) {
	w, r := newFirewalldFixture(t)
	w.firewalld.ports[layerPermanent] = append(w.firewalld.ports[layerPermanent], "6005/udp")
	e := applyOK(t, r, ActionFirewallOpen, "6005", "udp", "demo")
	w.firewalld.ports[layerPermanent] = []string{"2222/tcp", "6000-6010/udp"}
	undoOK(t, r, e.ID)
	if slices.Contains(w.firewalld.ports[layerRuntime], "6005/udp") || !slices.Contains(w.firewalld.ports[layerPermanent], "6000-6010/udp") {
		t.Errorf("ports %v", w.firewalld.ports)
	}
}

func TestVPNHubLeavesARangeAnAdminMadeSince(t *testing.T) {
	_, f, r := newVPNFirewalldFixture(t)
	e := applyOK(t, r, ActionVPNHubSetup, setupArgs...)
	public := f.layers[layerPermanent].objects["--zone=public"]
	public["ports"] = slices.DeleteFunc(public["ports"], func(p string) bool { return p == "51820/udp" })
	f.open(layerPermanent, "51000-52000/udp")
	before := f.snapshot()
	if _, err := r.Undo(t.Context(), e.ID); err == nil || !strings.Contains(err.Error(), "51000-52000/udp") {
		t.Errorf("undo: %v", err)
	}
	assertSame(t, "undo", f, before)
	applyOK(t, r, ActionVPNHubRemove)
	if slices.Contains(f.layers[layerRuntime].objects["--zone=public"]["ports"], "51820/udp") || !slices.Contains(public["ports"], "51000-52000/udp") {
		t.Errorf("runtime %v, permanent %v", f.layers[layerRuntime].objects["--zone=public"]["ports"], public["ports"])
	}
}
