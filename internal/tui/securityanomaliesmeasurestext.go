package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the countermeasures of a suspicion. The gap texts are looked up by their prefix and the action or reason
// the host service names.
const (
	textAnoProposal   kittui.TextID = "ano.proposal"
	textAnoDoSession  kittui.TextID = "ano.do.session"
	textAnoDoBlock    kittui.TextID = "ano.do.block"
	textAnoDoLock     kittui.TextID = "ano.do.lock"
	textAnoDoKey      kittui.TextID = "ano.do.key"
	textAnoGap        kittui.TextID = "ano.gap"
	textAnoGapAction  kittui.TextID = "ano.gap.action."
	textAnoGapWhy     kittui.TextID = "ano.gap.why."
	textKeyAnoRunOne  kittui.TextID = "key.ano.runone"
	textKeyAnoRunAll  kittui.TextID = "key.ano.runall"
	textKeyAnoBanTool kittui.TextID = "key.ano.bantool"
	textAskAnoBanTool kittui.TextID = "ask.ano.bantool"
)

func anomalyMeasuresEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAnoProposal:                      "proposal",
		textAnoDoSession:                     "End the session of %s",
		textAnoDoBlock:                       "Block %s for %s",
		textAnoDoLock:                        "Lock the account %s",
		textAnoDoKey:                         "Remove the SSH key %s of %s",
		textAnoGap:                           "Not proposed: %s. %s",
		textAnoGapAction + "session.end":     "end the session",
		textAnoGapAction + "address.block":   "block the address",
		textAnoGapAction + "user.lock":       "lock the account",
		textAnoGapAction + "user.remove-key": "remove an SSH key",
		textAnoGapWhy + "no-session":         "No session of this login is open, or it cannot be told which one it is.",
		textAnoGapWhy + "no-blocking-tool":   "Neither fail2ban nor CrowdSec is installed, so nothing here can block it.",
		textAnoGapWhy + "blocking-tool-off":  "fail2ban or CrowdSec is installed but does not run.",
		textAnoGapWhy + "last-admin":         "Nobody with administrator rights could log in afterwards.",
		textAnoGapWhy + "limit":              "As many proposals are open already as may be.",
		textAnoGapWhy + "more-keys":          "More SSH keys are new than are proposed. Check the keys of the account yourself.",
		textAnoGapWhy + "not-possible":       "This step does not work for this account, session or address.",
		textKeyAnoRunOne:                     "run this one",
		textKeyAnoRunAll:                     "run all proposals",
		textKeyAnoBanTool:                    "install fail2ban",
		textAskAnoBanTool:                    "Install fail2ban, which can block the address?",
	}
}

func anomalyMeasuresGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAnoProposal:                      "Vorschlag",
		textAnoDoSession:                     "Sitzung von %s beenden",
		textAnoDoBlock:                       "%s für %s sperren",
		textAnoDoLock:                        "Konto %s sperren",
		textAnoDoKey:                         "SSH-Schlüssel %s von %s entfernen",
		textAnoGap:                           "Nicht vorgeschlagen: %s. %s",
		textAnoGapAction + "session.end":     "Sitzung beenden",
		textAnoGapAction + "address.block":   "Adresse sperren",
		textAnoGapAction + "user.lock":       "Konto sperren",
		textAnoGapAction + "user.remove-key": "SSH-Schlüssel entfernen",
		textAnoGapWhy + "no-session":         "Zu dieser Anmeldung ist keine Sitzung offen, oder sie lässt sich nicht feststellen.",
		textAnoGapWhy + "no-blocking-tool":   "Weder fail2ban noch CrowdSec ist installiert, darum kann hier nichts sperren.",
		textAnoGapWhy + "blocking-tool-off":  "fail2ban oder CrowdSec ist installiert, läuft aber nicht.",
		textAnoGapWhy + "last-admin":         "Danach könnte sich niemand mit Administratorrechten anmelden.",
		textAnoGapWhy + "limit":              "Es sind schon so viele Vorschläge offen, wie erlaubt sind.",
		textAnoGapWhy + "more-keys":          "Es sind mehr SSH-Schlüssel neu, als vorgeschlagen werden. Prüfe die Schlüssel des Kontos selbst.",
		textAnoGapWhy + "not-possible":       "Dieser Schritt geht bei diesem Konto, dieser Sitzung oder Adresse nicht.",
		textKeyAnoRunOne:                     "diesen ausführen",
		textKeyAnoRunAll:                     "alle Vorschläge ausführen",
		textKeyAnoBanTool:                    "fail2ban installieren",
		textAskAnoBanTool:                    "fail2ban installieren, das die Adresse sperren kann?",
	}
}
