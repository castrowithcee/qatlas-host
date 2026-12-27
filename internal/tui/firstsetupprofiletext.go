package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the setup from a shipped profile.
const (
	textKeyFsProfile       kittui.TextID = "key.fsprofile"
	textTitleFsProfile     kittui.TextID = "title.fsprofile"
	textLeadFsProfile      kittui.TextID = "lead.fsprofile"
	textFieldFsBase        kittui.TextID = "field.fsbase"
	textHintFsBase         kittui.TextID = "hint.fsbase"
	textFieldFsRole        kittui.TextID = "field.fsrole"
	textHintFsRole         kittui.TextID = "hint.fsrole"
	textFsProfileNone      kittui.TextID = "fs.profile.none"
	textProblemFsProfile   kittui.TextID = "problem.fsprofile"
	textAskFsProfile       kittui.TextID = "ask.fs.profile"
	textFsProfileNothing   kittui.TextID = "fs.profile.nothing"
	textFsProfileEntries   kittui.TextID = "fs.profile.entries"
	textFsProfileLater     kittui.TextID = "fs.profile.later"
	textFsProfileAgain     kittui.TextID = "fs.profile.again"
	textFsProfileStillOpen kittui.TextID = "fs.profile.stillopen"
	textFsProfileBase      kittui.TextID = "fs.profile.secure-base"
	textFsProfileTraefik   kittui.TextID = "fs.profile.web-host-traefik"
	textFsProfileCaddy     kittui.TextID = "fs.profile.web-host-caddy"
	textFsProfileTest      kittui.TextID = "fs.profile.test-server"
)

func firstSetupProfileEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyFsProfile:   "shipped profile",
		textTitleFsProfile: "Setup from a profile of Qatlas Host",
		textLeadFsProfile: "Choose the base every host needs and, if you like, a role for its purpose. Qatlas Host shows per entry what it would do " +
			"and every change with its commands, and runs nothing before you confirm. The profiles hold no administrator and no password: " +
			"yours exists already. 'qhost profile show <name>' prints one as a file to change.",
		textFieldFsBase: "Base",
		textHintFsBase:  "Secure base host: hardened SSH, firewall with nothing more open, automatic updates and fail2ban.",
		textFieldFsRole: "Role",
		textHintFsRole: "Web host: Docker and the reverse proxy, and the ports 22, 80 and 443 open. Test server: git, make and Qatlas " +
			"Argus, with the firewall of the base. A role replaces what it names of the base as a whole, so it names fail2ban again.",
		textFsProfileNone:    "None",
		textProblemFsProfile: "Choose a base, a role or both.",
		textAskFsProfile:     "Set up the host from the profiles?",
		textFsProfileNothing: "Nothing of the profiles runs in this login.",
		textFsProfileEntries: "What the profiles ask for:",
		textFsProfileLater:   "The rest runs from a new login: the page says which. Choose the profiles there again.",
		textFsProfileAgain: "To go on with your profiles in the new login, start sudo qhost setup there and choose the base and the role " +
			"again with P.",
		textFsProfileStillOpen: "Not done by the profiles, and where to do it:",
		textFsProfileBase:      "Secure base host",
		textFsProfileTraefik:   "Web host with Docker and Traefik",
		textFsProfileCaddy:     "Web host with Docker and Caddy",
		textFsProfileTest:      "Test server with Qatlas Argus",
	}
}

func firstSetupProfileGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyFsProfile:   "Profil von Qatlas Host",
		textTitleFsProfile: "Einrichtung aus einem Profil von Qatlas Host",
		textLeadFsProfile: "Wähle die Grundlage, die jeder Host braucht, und auf Wunsch eine Rolle für seinen Zweck. Qatlas Host zeigt je Eintrag, " +
			"was es täte, und jede Änderung mit ihren Befehlen, und führt nichts aus, bevor du bestätigst. Die Profile enthalten keinen " +
			"Administrator und kein Passwort: Deiner besteht schon. 'qhost profile show <Name>' gibt eines als Datei zum Ändern aus.",
		textFieldFsBase: "Grundlage",
		textHintFsBase:  "Sicherer Grundhost: gehärtetes SSH, Firewall ohne weitere offene Ports, automatische Updates und fail2ban.",
		textFieldFsRole: "Rolle",
		textHintFsRole: "Web-Host: Docker und der Reverse-Proxy, dazu die Ports 22, 80 und 443 offen. Testserver: git, make und Qatlas " +
			"Argus, mit der Firewall der Grundlage. Eine Rolle ersetzt, was sie aus der Grundlage nennt, ganz, darum nennt sie fail2ban erneut.",
		textFsProfileNone:    "Keine",
		textProblemFsProfile: "Wähle eine Grundlage, eine Rolle oder beides.",
		textAskFsProfile:     "Den Host aus den Profilen einrichten?",
		textFsProfileNothing: "In dieser Anmeldung läuft nichts aus den Profilen.",
		textFsProfileEntries: "Was die Profile verlangen:",
		textFsProfileLater:   "Der Rest läuft aus einer neuen Anmeldung, die Seite sagt, aus welcher. Wähle die Profile dort erneut.",
		textFsProfileAgain: "Um mit deinen Profilen in der neuen Anmeldung weiterzumachen, starte dort sudo qhost setup und wähle die " +
			"Grundlage und die Rolle erneut mit P.",
		textFsProfileStillOpen: "Nicht durch die Profile erledigt, und wo du es erledigst:",
		textFsProfileBase:      "Sicherer Grundhost",
		textFsProfileTraefik:   "Web-Host mit Docker und Traefik",
		textFsProfileCaddy:     "Web-Host mit Docker und Caddy",
		textFsProfileTest:      "Testserver mit Qatlas Argus",
	}
}
