package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the Security area.
const (
	textAreaSecurity kittui.TextID = "area.security"
	textPageSSH      kittui.TextID = "page.ssh"
	textKeySSHHarden kittui.TextID = "key.sshharden"
	textSecNotRead   kittui.TextID = "sec.notread"
	textSecReading   kittui.TextID = "sec.reading"
	textSecPassword  kittui.TextID = "sec.password"
	textSecKbd       kittui.TextID = "sec.kbd"
	textSecRoot      kittui.TextID = "sec.root"
	textSecPubkey    kittui.TextID = "sec.pubkey"
	textSecExplain   kittui.TextID = "sec.explain"
	textSecNeedRoot  kittui.TextID = "sec.needroot"
	textAskSSH       kittui.TextID = "ask.ssh"
	textAskSSHFile   kittui.TextID = "ask.sshfile"
	textAskSSHBack   kittui.TextID = "ask.sshback"
	textHostDoneBack kittui.TextID = "host.donerevert"
)

func securityEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAreaSecurity: "Security",
		textPageSSH:      "SSH",
		textKeySSHHarden: "harden SSH",
		textSecNotRead:   "not read yet",
		textSecReading:   "reading",
		textSecPassword:  "Login with a password",
		textSecKbd:       "Login with a typed answer (keyboard-interactive)",
		textSecRoot:      "Login as root",
		textSecPubkey:    "Login with a key",
		textSecExplain:   "These are the settings the SSH server uses now, and a hardening is taken back unless a new login confirms it within %s.",
		textSecNeedRoot:  "Reading them needs root: press R and give your sudo password.",
		textAskSSH:       "Harden SSH: keys only, no login as root?",
		textAskSSHFile:   "Qatlas Host writes %s with:",
		textAskSSHBack: "Before you close this session, log in anew with your key from another terminal and run sudo qhost host confirm. " +
			"If nobody confirms within %s, the host takes the change back by itself.",
		textHostDoneBack: "Now log in anew with your key from another terminal and run sudo qhost host confirm %s within %s, or the change is taken back.",
	}
}

func securityGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAreaSecurity: "Sicherheit",
		textPageSSH:      "SSH",
		textKeySSHHarden: "SSH härten",
		textSecNotRead:   "noch nicht gelesen",
		textSecReading:   "wird gelesen",
		textSecPassword:  "Anmeldung mit Passwort",
		textSecKbd:       "Anmeldung mit getippter Antwort (keyboard-interactive)",
		textSecRoot:      "Anmeldung als root",
		textSecPubkey:    "Anmeldung mit Schlüssel",
		textSecExplain:   "Das sind die Einstellungen, die der SSH-Server jetzt benutzt, und ein Härten wird zurückgenommen, wenn es nicht innerhalb von %s eine neue Anmeldung bestätigt.",
		textSecNeedRoot:  "Zum Lesen ist root nötig: Drücke R und gib dein sudo-Passwort ein.",
		textAskSSH:       "SSH härten: nur Schlüssel, keine Anmeldung als root?",
		textAskSSHFile:   "Qatlas Host schreibt %s mit:",
		textAskSSHBack: "Melde dich vor dem Schließen dieser Sitzung mit deinem Schlüssel aus einem anderen Terminal neu an und führe sudo qhost host confirm aus. " +
			"Bestätigt niemand innerhalb von %s, nimmt der Host die Änderung von selbst zurück.",
		textHostDoneBack: "Melde dich jetzt mit deinem Schlüssel aus einem anderen Terminal neu an und führe sudo qhost host confirm %s aus, innerhalb von %s, sonst wird die Änderung zurückgenommen.",
	}
}
