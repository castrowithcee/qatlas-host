package stationtui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
)

// TestSendAProfileFromTheOwnStation sends a shipped profile and a file to a host with real SSH.
func TestSendAProfileFromTheOwnStation(t *testing.T) {
	host := pairclienttest.StartInvited(t, "office", "an invented backup key")
	u := newStation(t)
	u.pairs(host)

	u.p.Press("F")
	u.reads("1 ticked", host.Address, "possible")
	u.p.Press("enter")
	u.reads("secure-base", "web-host-caddy", "Another file")
	u.misses("Git repository")
	u.p.Press("enter", "ctrl+s")
	u.reads("Send secure-base", "takes the profile", "format: 1", "Layer Base", "send a profile")
	u.p.Press("enter")
	u.reads("Propose the profile secure-base for the layer Base?", "get it: 1.", host.Address)
	u.misses("sudo", "qhost control")
	u.p.Press("y")
	u.reads("Hosts that have the proposal: 1 of 1.", ": has the proposal")

	host.DecideProfiles(control.ProposalApplied, &control.ProposalProfileOutcome{Aligned: 3, Open: 2})
	u.p.Press("esc", "enter", "end")
	u.reads("partly matched, open differences: 2: Profile for the layer Base")

	secret := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(secret, []byte("format: 1\nadmin:\n  user: demo\n  password: an-invented-word\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	u.p.Press("F", "enter", "end", "enter")
	paste(u.p, secret)
	u.p.Press("enter", "down", "enter", "ctrl+s")
	u.reads("This profile is not sent", "password", "never leaves this computer")
	u.misses("an-invented-word")
	u.p.Press("enter")
	if u.model().windows.Active() {
		t.Fatal("a profile with a password can be sent")
	}
}
