package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the section of the blocked addresses on the Firewall tab.
const (
	textFwSecRules      kittui.TextID = "fw.sec.rules"
	textFwSecBans       kittui.TextID = "fw.sec.bans"
	textKeyBanLift      kittui.TextID = "key.banlift"
	textKeyShowBans     kittui.TextID = "key.showbans"
	textBanColTool      kittui.TextID = "ban.col.tool"
	textBanColJail      kittui.TextID = "ban.col.jail"
	textBanColAddress   kittui.TextID = "ban.col.address"
	textBanColSince     kittui.TextID = "ban.col.since"
	textBanColEnds      kittui.TextID = "ban.col.ends"
	textBanNoEnd        kittui.TextID = "ban.noend"
	textBanEmpty        kittui.TextID = "ban.empty"
	textBanExplain      kittui.TextID = "ban.explain"
	textBanRange        kittui.TextID = "ban.range"
	textBanFailed       kittui.TextID = "ban.failed"
	textBanNoTool       kittui.TextID = "ban.notool"
	textBanNotInstalled kittui.TextID = "ban.notinstalled"
	textBanNotRunning   kittui.TextID = "ban.notrunning"
	textBanNoReadKey    kittui.TextID = "ban.noreadkey"
	textBanVaultLocked  kittui.TextID = "ban.vaultlocked"
	textBanBoth         kittui.TextID = "ban.both"
	textBanSkipped      kittui.TextID = "ban.skipped"
	textBanTruncated    kittui.TextID = "ban.truncated"
	textAskBanLiftF2b   kittui.TextID = "ask.banlift.f2b"
	textAskBanLiftCS    kittui.TextID = "ask.banlift.cs"
	textBanLeadF2b      kittui.TextID = "ban.lead.f2b"
	textBanLeadCS       kittui.TextID = "ban.lead.cs"
)

func firewallBansEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFwSecRules:      "Rules and ports",
		textFwSecBans:       "Blocked addresses",
		textKeyBanLift:      "lift ban",
		textKeyShowBans:     "show bans",
		textBanColTool:      "tool",
		textBanColJail:      "jail or scenario",
		textBanColAddress:   "address",
		textBanColSince:     "since",
		textBanColEnds:      "ends",
		textBanNoEnd:        "no end",
		textBanEmpty:        "No address is blocked right now.",
		textBanExplain:      "Every row is an address that fail2ban or CrowdSec blocks on this host right now. Lifting a ban lets the address try again at once, and a later failed login can block it again.",
		textBanRange:        "This is a range of addresses that CrowdSec blocks. Qatlas Host lifts single addresses only, because lifting a range would also lift other bans inside it. To lift it, run: sudo cscli decisions delete --range",
		textBanFailed:       "The blocked addresses could not be read: %s",
		textBanNoTool:       "Neither fail2ban nor CrowdSec is installed, so nothing blocks attackers on this host. You can install one on the Software page.",
		textBanNotInstalled: "%s is not installed, so it blocks nothing here.",
		textBanNotRunning:   "%s is not running or cannot be read, so its bans are not listed.",
		textBanNoReadKey:    "Qatlas Host has no read key that %s accepts, so its bans are not listed. Install it with Qatlas Host or take it over on the Software page.",
		textBanVaultLocked:  "The read key for %s is in the vault of the host service, which is locked, so its bans are not listed. Unlock it with: sudo qhost vault unlock",
		textBanBoth:         "fail2ban and CrowdSec both run on this host. Both read the same logins, so both can block the same address. Lifting a ban in one tool leaves the ban of the other.",
		textBanSkipped:      "%d jails, lines or decisions could not be read and are left out.",
		textBanTruncated:    "The list is not complete.",
		textAskBanLiftF2b:   "Lift the ban of %s in the fail2ban jail %s?",
		textAskBanLiftCS:    "Lift every CrowdSec ban of %s?",
		textBanLeadF2b:      "fail2ban lifts the ban in this jail only. If the address fails to log in again, fail2ban can block it again.",
		textBanLeadCS:       "CrowdSec deletes every ban for exactly this address, also one from its shared block list. The undo blocks it again for the time it had left.",
	}
}

func firewallBansGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFwSecRules:      "Regeln und Ports",
		textFwSecBans:       "Gesperrte Adressen",
		textKeyBanLift:      "Sperre aufheben",
		textKeyShowBans:     "Sperren zeigen",
		textBanColTool:      "Werkzeug",
		textBanColJail:      "Jail oder Szenario",
		textBanColAddress:   "Adresse",
		textBanColSince:     "seit",
		textBanColEnds:      "endet",
		textBanNoEnd:        "ohne Ende",
		textBanEmpty:        "Gerade ist keine Adresse gesperrt.",
		textBanExplain:      "Jede Zeile ist eine Adresse, die fail2ban oder CrowdSec auf diesem Host gerade sperrt. Wer eine Sperre aufhebt, lässt die Adresse sofort wieder zu. Eine spätere fehlgeschlagene Anmeldung kann sie erneut sperren.",
		textBanRange:        "Das ist ein Adressbereich, den CrowdSec sperrt. Qatlas Host hebt nur einzelne Adressen auf, weil das Aufheben eines Bereichs auch andere Sperren darin aufhöbe. Zum Aufheben führe aus: sudo cscli decisions delete --range",
		textBanFailed:       "Die gesperrten Adressen konnten nicht gelesen werden: %s",
		textBanNoTool:       "Weder fail2ban noch CrowdSec ist installiert, darum sperrt auf diesem Host nichts Angreifer aus. Du kannst eines davon auf der Seite Software installieren.",
		textBanNotInstalled: "%s ist nicht installiert und sperrt hier nichts.",
		textBanNotRunning:   "%s läuft nicht oder lässt sich nicht lesen, darum stehen seine Sperren nicht in der Liste.",
		textBanNoReadKey:    "Qatlas Host hat keinen Leseschlüssel, den %s annimmt, darum stehen seine Sperren nicht in der Liste. Installiere es mit Qatlas Host oder übernimm es auf der Seite Software.",
		textBanVaultLocked:  "Der Leseschlüssel für %s liegt im Tresor des Host-Dienstes, der geschlossen ist, darum stehen seine Sperren nicht in der Liste. Öffne ihn mit: sudo qhost vault unlock",
		textBanBoth:         "fail2ban und CrowdSec laufen beide auf diesem Host. Beide lesen dieselben Anmeldungen und können dieselbe Adresse sperren. Wer die Sperre in einem Werkzeug aufhebt, lässt die Sperre des anderen bestehen.",
		textBanSkipped:      "%d Jails, Zeilen oder Entscheidungen konnten nicht gelesen werden und fehlen.",
		textBanTruncated:    "Die Liste ist nicht vollständig.",
		textAskBanLiftF2b:   "Die Sperre von %s im fail2ban-Jail %s aufheben?",
		textAskBanLiftCS:    "Jede CrowdSec-Sperre von %s aufheben?",
		textBanLeadF2b:      "fail2ban hebt die Sperre nur in diesem Jail auf. Scheitert die Adresse erneut bei der Anmeldung, kann fail2ban sie wieder sperren.",
		textBanLeadCS:       "CrowdSec löscht jede Sperre genau dieser Adresse, auch eine aus seiner gemeinsamen Sperrliste. Rückgängig sperrt es sie für die Restzeit wieder.",
	}
}
