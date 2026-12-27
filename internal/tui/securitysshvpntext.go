package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The texts of SSH from outside on the page SSH.
const (
	textKeySSHVPNClose     kittui.TextID = "key.sshvpn.close"
	textKeySSHVPNOpen      kittui.TextID = "key.sshvpn.open"
	textSecVPNTitle        kittui.TextID = "sec.sshvpn.title"
	textSecVPNNetwork      kittui.TextID = "sec.sshvpn.network"
	textSecVPNStEveryone   kittui.TextID = "sec.sshvpn.st.everyone"
	textSecVPNStVPN        kittui.TextID = "sec.sshvpn.st.vpn"
	textSecVPNStWaiting    kittui.TextID = "sec.sshvpn.st.waiting"
	textSecVPNStUnknown    kittui.TextID = "sec.sshvpn.st.unknown"
	textSecVPNEveryone     kittui.TextID = "sec.sshvpn.everyone"
	textSecVPNClosed       kittui.TextID = "sec.sshvpn.closed"
	textSecVPNWaiting      kittui.TextID = "sec.sshvpn.waiting"
	textSecVPNUnknown      kittui.TextID = "sec.sshvpn.unknown"
	textAskSSHVPNClose     kittui.TextID = "ask.sshvpn.close"
	textAskSSHVPNCloseWhat kittui.TextID = "ask.sshvpn.closewhat"
	textAskSSHVPNLockout   kittui.TextID = "ask.sshvpn.lockout"
	textAskSSHVPNBack      kittui.TextID = "ask.sshvpn.back"
	textHostDoneBackSSHVPN kittui.TextID = "host.donerevertsshvpn"
	textAskSSHVPNOpen      kittui.TextID = "ask.sshvpn.open"
	textAskSSHVPNOpenWhat  kittui.TextID = "ask.sshvpn.openwhat"
)

func securitySSHVPNEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeySSHVPNClose:   "SSH via VPN only",
		textKeySSHVPNOpen:    "open SSH to everyone",
		textSecVPNTitle:      "SSH from outside",
		textSecVPNNetwork:    "Network of your VPN: %s",
		textSecVPNStEveryone: "open to everyone",
		textSecVPNStVPN:      "only through the VPN",
		textSecVPNStWaiting:  "closed, waits for confirmation",
		textSecVPNStUnknown:  "not known",
		textSecVPNEveryone: "Anyone on the internet can try to log in to SSH. That is the default, and it is your choice to change it: press O to let only your VPN reach SSH. " +
			"Before that, make sure you can log in through the VPN. Qatlas Host adds a firewall rule for your VPN, removes the rule for everyone and takes the change back after %s unless you confirm it from a new login through the VPN.",
		textSecVPNClosed: "Only the network of your VPN can reach SSH. If the VPN stops working, nobody can log in over the network: only the console of your provider gets you back in. Press O to open SSH to everyone again, at any time.",
		textSecVPNWaiting: "Open a new SSH login through the VPN and run sudo qhost host confirm %s there (or confirm in the Overview of that login). A login from outside the VPN cannot confirm. " +
			"Without a confirmation the host takes the change back by itself and SSH is open to everyone again.",
		textSecVPNUnknown:  "Qatlas Host cannot tell who can reach SSH here. It reads and changes this only where ufw or firewalld leads the firewall and SSH listens on one port, and calls SSH closed only while no other rule lets it in.",
		textAskSSHVPNClose: "Let only your VPN (%s) reach SSH?",
		textAskSSHVPNCloseWhat: "Qatlas Host adds a firewall rule that lets only the network %s reach the SSH port, then removes the rule that lets everyone in. " +
			"SSH logins that are open stay open.",
		textAskSSHVPNLockout: "If the VPN stops working, nobody can log in to this host over the network any more: only the console of your provider gets you back in.",
		textAskSSHVPNBack: "The host takes the change back by itself after %s unless you confirm it: open a NEW SSH login through the VPN and run sudo qhost host confirm <journal id> there. " +
			"A login from outside the VPN cannot confirm. Opening SSH again is possible at any time.",
		textHostDoneBackSSHVPN: "Now open a new SSH login through the VPN and run sudo qhost host confirm %[1]s there within %[2]s, or SSH is open to everyone again. " +
			"Do not close this session before.",
		textAskSSHVPNOpen:     "Open SSH to everyone again?",
		textAskSSHVPNOpenWhat: "Qatlas Host adds the firewall rule that lets everyone reach the SSH port and removes the rule for the network %s. There is no deadline.",
	}
}

func securitySSHVPNGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeySSHVPNClose:   "SSH nur über VPN",
		textKeySSHVPNOpen:    "SSH für alle öffnen",
		textSecVPNTitle:      "SSH von außen",
		textSecVPNNetwork:    "Netz deines VPN: %s",
		textSecVPNStEveryone: "offen für alle",
		textSecVPNStVPN:      "nur über das VPN",
		textSecVPNStWaiting:  "geschlossen, wartet auf Bestätigung",
		textSecVPNStUnknown:  "nicht bekannt",
		textSecVPNEveryone: "Jeder im Internet kann versuchen, sich per SSH anzumelden. Das ist der Standard, und es bleibt deine Entscheidung: Drücke O, damit nur dein VPN SSH erreicht. " +
			"Stelle vorher sicher, dass du dich über das VPN anmelden kannst. Qatlas Host legt eine Firewall-Regel für dein VPN an, entfernt die Regel für alle und nimmt die Änderung nach %s zurück, wenn du sie nicht aus einer neuen Anmeldung über das VPN bestätigst.",
		textSecVPNClosed: "Nur das Netz deines VPN erreicht SSH. Fällt das VPN aus, kann sich niemand mehr über das Netzwerk anmelden: Nur die Konsole deines Anbieters bringt dich dann wieder hinein. Drücke O, um SSH jederzeit wieder für alle zu öffnen.",
		textSecVPNWaiting: "Öffne eine neue SSH-Anmeldung über das VPN und führe dort sudo qhost host confirm %s aus (oder bestätige in der Übersicht dieser Anmeldung). Eine Anmeldung von außerhalb des VPN kann nicht bestätigen. " +
			"Ohne Bestätigung nimmt der Host die Änderung von selbst zurück, und SSH ist wieder für alle offen.",
		textSecVPNUnknown:  "Qatlas Host kann hier nicht sagen, wer SSH erreicht. Es liest und ändert das nur, wo ufw oder firewalld die Firewall führt und SSH auf einem Port lauscht, und nennt SSH nur geschlossen, solange keine andere Regel es hineinlässt.",
		textAskSSHVPNClose: "Nur dein VPN (%s) an SSH lassen?",
		textAskSSHVPNCloseWhat: "Qatlas Host legt eine Firewall-Regel an, die nur dem Netz %s den SSH-Port öffnet, und entfernt dann die Regel, die alle hineinlässt. " +
			"Offene SSH-Anmeldungen bleiben offen.",
		textAskSSHVPNLockout: "Fällt das VPN aus, kann sich niemand mehr über das Netzwerk an diesem Host anmelden: Nur die Konsole deines Anbieters bringt dich dann wieder hinein.",
		textAskSSHVPNBack: "Der Host nimmt die Änderung nach %s von selbst zurück, wenn du sie nicht bestätigst: Öffne eine NEUE SSH-Anmeldung über das VPN und führe dort sudo qhost host confirm <Journal-ID> aus. " +
			"Eine Anmeldung von außerhalb des VPN kann nicht bestätigen. SSH wieder zu öffnen ist jederzeit möglich.",
		textHostDoneBackSSHVPN: "Öffne jetzt eine neue SSH-Anmeldung über das VPN und führe dort sudo qhost host confirm %[1]s aus, innerhalb von %[2]s, sonst ist SSH wieder für alle offen. " +
			"Schließe diese Sitzung nicht vorher.",
		textAskSSHVPNOpen:     "SSH wieder für alle öffnen?",
		textAskSSHVPNOpenWhat: "Qatlas Host legt die Firewall-Regel an, die allen den SSH-Port öffnet, und entfernt die Regel für das Netz %s. Es gibt keine Frist.",
	}
}
