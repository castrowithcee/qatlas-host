package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

const sshOpenJSON = `{"password_authentication":"yes","kbd_interactive_authentication":"yes","permit_root_login":"prohibit-password","pubkey_authentication":"yes","hardened":false}`
const sshHardJSON = `{"password_authentication":"no","kbd_interactive_authentication":"no","permit_root_login":"no","pubkey_authentication":"yes","hardened":true}`

func securityModel(t *testing.T, lang i18n.Lang, read string) (*Model, *fakeRoot) {
	t.Helper()
	m := newTestModel(t, lang, demoBackend(), wideWidth, 40)
	m.euid = func() int { return 1000 }
	f := &fakeRoot{report: appliedReport(hostchange.ActionSSHHarden)}
	f.reports = func(argv []string) string {
		if slices.Contains(argv, "ssh") {
			return read
		}
		return appliedReport(hostchange.ActionSSHHarden)
	}
	m.root = f.hook()
	send(m, "tab:security/ssh")
	return m, f
}

func TestSecurityReadsOnReloadAndShowsTheEffectiveValues(t *testing.T) {
	m, f := securityModel(t, i18n.English, sshOpenJSON)
	if screen := flat(m.render()); !strings.Contains(screen, "not read yet") || len(f.reqs) != 0 {
		t.Fatalf("the page reads without sudo or lacks its hint:\n%s", screen)
	}
	send(m, "R")
	screen := flat(m.render())
	for _, want := range []string{"Login with a password: yes", "Login as root: prohibit-password", "passwords or root login allowed", "harden SSH"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the page lacks %q:\n%s", want, screen)
		}
	}
}

func TestSecurityHardensWithADeadline(t *testing.T) {
	m, f := securityModel(t, i18n.English, sshOpenJSON)
	send(m, "R", "e")
	if m.modal == nil {
		t.Fatalf("no confirmation:\n%s", m.render())
	}
	screen := flat(m.render())
	for _, want := range []string{"Harden SSH", "00-qhost-hardening.conf", "PermitRootLogin no", "within 10m"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the confirmation lacks %q:\n%s", want, screen)
		}
	}
	send(m, "y")
	want := []string{"host", "apply", "--confirm", "--output", "json", "--revert-after", "10m", "--", hostchange.ActionSSHHarden}
	if !slices.ContainsFunc(f.reqs, func(r HostRequest) bool { return slices.Equal(r.Args, want) }) {
		t.Fatalf("requests %v, want one with %q", f.reqs, want)
	}
}

func TestSecurityOffersNothingOnceHardened(t *testing.T) {
	m, _ := securityModel(t, i18n.German, sshHardJSON)
	send(m, "R")
	screen := flat(m.render())
	if !strings.Contains(screen, "nur Schlüssel, keine Anmeldung als root") || strings.Contains(screen, "SSH härten") {
		t.Errorf("the page offers the hardening again or lacks the state:\n%s", screen)
	}
}
