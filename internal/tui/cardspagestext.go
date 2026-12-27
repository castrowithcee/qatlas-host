package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The titles and texts of the cards of the remaining pages.
const (
	textCardFileDo        kittui.TextID = "card.file.do"
	textCardStorageDo     kittui.TextID = "card.storage.do"
	textCardVaultLockedDo kittui.TextID = "card.vault.locked.do"
	textCardVaultPlainDo  kittui.TextID = "card.vault.plain.do"
	textCardProfMergeDo   kittui.TextID = "card.profiles.merge.do"
	textCardHeldOne       kittui.TextID = "card.held.one"
	textCardHeldMany      kittui.TextID = "card.held.many"
	textCardEngineDo      kittui.TextID = "card.engine.do"
	textCardStaleShown    kittui.TextID = "card.stale.shown"
	textCardBkReadDo      kittui.TextID = "card.backup.read.do"
	textCardChkReadDo     kittui.TextID = "card.check.read.do"
	textCardChkNeverDo    kittui.TextID = "card.check.never.do"
	textCardChkRanDo      kittui.TextID = "card.check.ran.do"
	textCardUncommittedDo kittui.TextID = "card.uncommitted.do"
	textCardStkSizeDo     kittui.TextID = "card.detail.size.do"
	textCardStkGrantsDo   kittui.TextID = "card.detail.grants.do"
	textCardNeedsRoot     kittui.TextID = "card.needsroot"
	textCardStkFailure    kittui.TextID = "card.detail.failure"
	textCardStkFailureDo  kittui.TextID = "card.detail.failure.do"
	textCardStkRepair     kittui.TextID = "card.detail.repair"
	textCardStkRepairDo   kittui.TextID = "card.detail.repair.do"
	textCardStkDirs       kittui.TextID = "card.detail.dirs"
	textCardStkPorts      kittui.TextID = "card.detail.ports"
	textCardStkVersions   kittui.TextID = "card.detail.versions"
	textCardStkSize       kittui.TextID = "card.detail.size"
	textCardStkGrants     kittui.TextID = "card.detail.grants"
	textCardStkNet        kittui.TextID = "card.detail.network"
	textCardStkMajor      kittui.TextID = "card.detail.major"
	textCardStkRead       kittui.TextID = "card.detail.read"
	textCardNotRead       kittui.TextID = "card.notread"
	textCardNotUsable     kittui.TextID = "card.notusable"
	textCardSetRead       kittui.TextID = "card.settings.read"
	textCardStorage       kittui.TextID = "card.storage"
	textCardSchedule      kittui.TextID = "card.schedule"
	textCardHooks         kittui.TextID = "card.hooks"
	textCardHookProxy     kittui.TextID = "card.hookproxy"
	textCardBkSwitch      kittui.TextID = "card.bkswitch"
	textCardChoice        kittui.TextID = "card.choice"
	textCardWindow        kittui.TextID = "card.window"
	textCardHeld          kittui.TextID = "card.held"
	textCardHeldRead      kittui.TextID = "card.held.read"
	textCardVaultRead     kittui.TextID = "card.vault.read"
	textCardVaultLocked   kittui.TextID = "card.vault.locked"
	textCardVaultPlain    kittui.TextID = "card.vault.plain"
	textCardProfMerge     kittui.TextID = "card.profiles.merge"
	textCardProfDrift     kittui.TextID = "card.profiles.drift"
	textCardProfSource    kittui.TextID = "card.profiles.source"
	textCardChanges       kittui.TextID = "card.changes.read"
	textCardConflict      kittui.TextID = "card.changes.conflict"
	textCardListCut       kittui.TextID = "card.list.cut"
	textCardChangesCutDo  kittui.TextID = "card.changes.cut.do"
	textCardChangesPart   kittui.TextID = "card.changes.part"
	textCardHistory       kittui.TextID = "card.history.read"
	textCardKeyRead       kittui.TextID = "card.key.read"
	textCardUncommitted   kittui.TextID = "card.uncommitted"
	textCardContainers    kittui.TextID = "card.containers.read"
	textCardEngine        kittui.TextID = "card.engine"
	textCardInbox         kittui.TextID = "card.inbox"
	textCardRollout       kittui.TextID = "card.rollout"
	textCardRunLog        kittui.TextID = "card.runlog"
	textCardContainerLog  kittui.TextID = "card.containerlog"
	textCardResources     kittui.TextID = "card.resources"
	textCardSoftware      kittui.TextID = "card.software"
	textCardSoftwareOld   kittui.TextID = "card.software.old"
	textCardRcpStale      kittui.TextID = "card.recipe.stale"
	textCardRcpPartial    kittui.TextID = "card.recipe.partial"
	textCardRcpOld        kittui.TextID = "card.recipe.old"
	textCardRoutes        kittui.TextID = "card.routes"
	textCardRoutesRead    kittui.TextID = "card.routes.read"
	textCardNet           kittui.TextID = "card.net"
	textCardPublic        kittui.TextID = "card.public"
	textCardVPNRead       kittui.TextID = "card.vpn.read"
	textCardTailscale     kittui.TextID = "card.tailscale"
	textCardNetbird       kittui.TextID = "card.netbird"
	textCardDNS           kittui.TextID = "card.dns"
	textCardBkRead        kittui.TextID = "card.backup.read"
	textCardBkResult      kittui.TextID = "card.backup.result"
	textCardBkFailed      kittui.TextID = "card.backup.failed"
	textCardBkDumps       kittui.TextID = "card.backup.dumps"
	textCardBkCheckRead   kittui.TextID = "card.backup.checkread"
	textCardBkCheck       kittui.TextID = "card.backup.check"
	textCardBkForeign     kittui.TextID = "card.backup.foreign"
	textCardBkForeignDo   kittui.TextID = "card.backup.foreign.do"
	textCardBkNotice      kittui.TextID = "card.backup.notice"
	textCardBkSnap        kittui.TextID = "card.backup.snap"
	textCardBkTargets     kittui.TextID = "card.backup.targets"
	textCardBkKeys        kittui.TextID = "card.backup.keys"
	textCardUsage         kittui.TextID = "card.usage"
	textCardChkRead       kittui.TextID = "card.check.read"
	textCardChkNever      kittui.TextID = "card.check.never"
	textCardChkPartial    kittui.TextID = "card.check.partial"
	textCardChkFailed     kittui.TextID = "card.check.failed"
	textCardChkStale      kittui.TextID = "card.check.stale"
)

var pageCardTexts = map[kittui.TextID]tuiparts.Pair{
	textCardFileDo:        {"%s. The file is left as it is. Fix it or move it aside.", "%s. Die Datei bleibt, wie sie ist. Behebe das oder lege sie beiseite."},
	textCardStorageDo:     {"%s: %s. Its stores are not shown.", "%s: %s. Seine Speicher werden nicht gezeigt."},
	textCardVaultLockedDo: {"%s. The credentials of the host cannot be used, so its channels cannot send. {vault} opens it with the passphrase or the recovery key.", "%s. Die Zugangsdaten des Hosts sind nicht nutzbar, seine Kanäle können nicht senden. {vault} öffnet ihn mit Passphrase oder Wiederherstellungsschlüssel."},
	textCardVaultPlainDo:  {"Credentials without a vault: %d. {vault} sets up a vault that encrypts them.", "Zugangsdaten ohne Tresor: %d. {vault} richtet einen Tresor ein, der sie verschlüsselt."},
	textCardProfMergeDo:   {"%s Replace or remove the profile that is named.", "%s Ersetze oder entferne das genannte Profil."},
	textCardHeldOne:       {"%d new stack is held back since %s and does not run.", "%d neuer Stack ist seit %s angehalten und läuft nicht."},
	textCardHeldMany:      {"%d new stacks are held back since %s, none of them runs.", "%d neue Stacks sind seit %s angehalten, keiner davon läuft."},
	textCardEngineDo:      {"Engine %s: %s.", "Engine %s: %s."},
	textCardStaleShown:    {"What is shown is from the last time it worked.", "Gezeigt wird der Stand vom letzten erfolgreichen Lesen."},
	textCardBkReadDo:      {"%s. Only root and the administrators in the group qhost may read this.", "%s. Nur root und die Administratoren der Gruppe qhost dürfen das lesen."},
	textCardChkReadDo:     {"See the log of the host service.", "Sieh ins Protokoll des Host-Dienstes."},
	textCardChkNeverDo:    {"A comparison runs once a day.", "Ein Vergleich läuft einmal am Tag."},
	textCardChkRanDo:      {"Run of %s: %s.", "Lauf vom %s: %s."},
	textCardUncommittedDo: {"Updates leave it out until the changes are committed or discarded.", "Updates lassen ihn aus, bis die Änderungen committet oder verworfen sind."},
	textCardStkSizeDo:     {"Less is free than the next backup is expected to need. The backup is not blocked.", "Es ist weniger frei, als das nächste Backup voraussichtlich braucht. Das Backup wird nicht blockiert."},
	textCardStkGrantsDo:   {"%s. So none of them counts.", "%s. Darum zählt keine davon."},
	textCardNeedsRoot:     {"Only root can read this, so this page cannot show it.", "Nur root kann das lesen, darum kann diese Seite es nicht zeigen."},
	textCardStkFailure:    {"A container of the stack failed.", "Ein Container des Stacks ist ausgefallen."},
	textCardStkFailureDo:  {"Look at the log of the container and repair the cause.", "Sieh dir das Log des Containers an und behebe die Ursache."},
	textCardStkRepair:     {"The automatic repair of the stack is halted.", "Die automatische Reparatur des Stacks ist angehalten."},
	textCardStkRepairDo:   {"It stopped on %s after %d of %d attempts. {resume} in Deployment > Stacks releases it.", "Sie wurde am %s nach %d von %d Versuchen angehalten. {resume} in Deployment > Stacks gibt sie frei."},
	textCardStkDirs:       {"The stack is missing data directories.", "Dem Stack fehlen Datenordner."},
	textCardStkPorts:      {"The firewall blocks ports of the stack.", "Die Firewall sperrt Ports des Stacks."},
	textCardStkVersions:   {"The versions of the stack are not checked completely.", "Die Versionen des Stacks sind nicht vollständig geprüft."},
	textCardStkSize:       {"The space for the next backup is short.", "Der Platz für das nächste Backup ist knapp."},
	textCardStkGrants:     {"The grants of the stack cannot be read.", "Die Freigaben des Stacks lassen sich nicht lesen."},
	textCardStkNet:        {"The network join of the stack does nothing.", "Der Netzwerkbeitritt des Stacks bewirkt nichts."},
	textCardStkMajor:      {"The notes of a major version are not read.", "Die Hinweise zu einer Hauptversion sind nicht gelesen."},
	textCardStkRead:       {"Some parts of the stack cannot be read.", "Teile des Stacks lassen sich nicht lesen."},
	textCardNotRead:       {"Not read.", "Nicht gelesen."},
	textCardNotUsable:     {"The choice cannot be changed here.", "Die Wahl lässt sich hier nicht ändern."},
	textCardSetRead:       {"This page cannot be read.", "Diese Seite lässt sich nicht lesen."},
	textCardStorage:       {"A service could not be read.", "Ein Dienst ließ sich nicht lesen."},
	textCardSchedule:      {"The schedule cannot be read.", "Der Zeitplan lässt sich nicht lesen."},
	textCardHooks:         {"The webhook receiver cannot be used.", "Der Webhook-Empfänger ist nicht nutzbar."},
	textCardHookProxy:     {"The webhook receiver is reachable without encryption.", "Der Webhook-Empfänger ist ohne Verschlüsselung erreichbar."},
	textCardBkSwitch:      {"The backup switch of this host cannot be used.", "Der Backup-Schalter dieses Hosts ist nicht nutzbar."},
	textCardChoice:        {"The choice of this host cannot be used.", "Die Wahl dieses Hosts ist nicht nutzbar."},
	textCardWindow:        {"The maintenance window has a warning.", "Das Wartungsfenster hat eine Warnung."},
	textCardHeld:          {"New stacks wait for your decision.", "Neue Stacks warten auf deine Entscheidung."},
	textCardHeldRead:      {"The held back stacks cannot be read.", "Die angehaltenen Stacks lassen sich nicht lesen."},
	textCardVaultRead:     {"The state of the vault cannot be read.", "Der Zustand des Tresors lässt sich nicht lesen."},
	textCardVaultLocked:   {"The vault is locked.", "Der Tresor ist gesperrt."},
	textCardVaultPlain:    {"Credentials of the host lie unencrypted.", "Zugangsdaten des Hosts liegen unverschlüsselt."},
	textCardProfMerge:     {"The profiles cannot be merged.", "Die Profile lassen sich nicht zusammenführen."},
	textCardProfDrift:     {"The profiles are not compared with the host.", "Die Profile sind nicht mit dem Host verglichen."},
	textCardProfSource:    {"The profile source is not up to date.", "Die Profilquelle ist nicht auf dem Stand."},
	textCardChanges:       {"The changes cannot be read.", "Die Änderungen lassen sich nicht lesen."},
	textCardConflict:      {"A merge is open in this folder.", "In diesem Ordner ist ein Merge offen."},
	textCardListCut:       {"The list is not complete.", "Die Liste ist nicht vollständig."},
	textCardChangesCutDo:  {"More changes are waiting. They show once some of these are committed, and Qatlas Host cannot show all of them at once.", "Es warten weitere Änderungen. Sie erscheinen, sobald einige dieser committet sind, und Qatlas Host kann nicht alle auf einmal zeigen."},
	textCardChangesPart:   {"Not every folder gives its changes.", "Nicht jeder Ordner liefert seine Änderungen."},
	textCardHistory:       {"The history cannot be read.", "Der Verlauf lässt sich nicht lesen."},
	textCardKeyRead:       {"The key of the folder cannot be read.", "Der Schlüssel des Ordners lässt sich nicht lesen."},
	textCardUncommitted:   {"The folder has uncommitted changes.", "Der Ordner hat nicht committete Änderungen."},
	textCardContainers:    {"The containers cannot be read.", "Die Container lassen sich nicht lesen."},
	textCardEngine:        {"An engine of the host was not checked.", "Eine Engine des Hosts wurde nicht geprüft."},
	textCardInbox:         {"Not every service gives its proposals.", "Nicht jeder Dienst liefert seine Vorschläge."},
	textCardRollout:       {"The rollout cannot go on as planned.", "Das Ausrollen kann nicht wie geplant weiterlaufen."},
	textCardRunLog:        {"The log of the run cannot be read.", "Das Log des Laufs lässt sich nicht lesen."},
	textCardContainerLog:  {"The log cannot be read.", "Das Log lässt sich nicht lesen."},
	textCardResources:     {"The resources cannot be read.", "Die Ressourcen lassen sich nicht lesen."},
	textCardSoftware:      {"The recipes cannot be read.", "Die Rezepte lassen sich nicht lesen."},
	textCardSoftwareOld:   {"The recipes shown are old.", "Die gezeigten Rezepte sind alt."},
	textCardRcpStale:      {"The tool is no longer on the host.", "Das Werkzeug ist nicht mehr auf dem Host."},
	textCardRcpPartial:    {"The tool is installed only in part.", "Das Werkzeug ist nur teilweise installiert."},
	textCardRcpOld:        {"A package is too old for the tool.", "Ein Paket ist zu alt für das Werkzeug."},
	textCardRoutes:        {"Not every route could be read.", "Nicht jede Route ließ sich lesen."},
	textCardRoutesRead:    {"The routes cannot be read.", "Die Routen lassen sich nicht lesen."},
	textCardNet:           {"The network cannot be read.", "Das Netzwerk lässt sich nicht lesen."},
	textCardPublic:        {"The public address is not known.", "Die öffentliche Adresse ist nicht bekannt."},
	textCardVPNRead:       {"The state of the VPN is old.", "Der Zustand des VPN ist alt."},
	textCardTailscale:     {"The state of Tailscale is old.", "Der Zustand von Tailscale ist alt."},
	textCardNetbird:       {"The state of NetBird is old.", "Der Zustand von NetBird ist alt."},
	textCardDNS:           {"The DNS name could not be checked.", "Der DNS-Name ließ sich nicht prüfen."},
	textCardBkRead:        {"The regular backup cannot be read.", "Das regelmäßige Backup lässt sich nicht lesen."},
	textCardBkResult:      {"The result of the last backup is unknown.", "Das Ergebnis des letzten Backups ist unbekannt."},
	textCardBkFailed:      {"The last backup failed.", "Das letzte Backup ist gescheitert."},
	textCardBkDumps:       {"A database dump of the last backup failed.", "Ein Datenbank-Dump des letzten Backups ist gescheitert."},
	textCardBkCheckRead:   {"The result of the weekly check is unknown.", "Das Ergebnis der wöchentlichen Prüfung ist unbekannt."},
	textCardBkCheck:       {"The weekly check of the backup failed.", "Die wöchentliche Prüfung des Backups ist gescheitert."},
	textCardBkForeignDo:   {"Only root can read these places: %s. This page cannot read them.", "Nur root kann diese Orte lesen: %s. Diese Seite kann sie nicht lesen."},
	textCardBkForeign:     {"Not every other backup could be read.", "Nicht jedes andere Backup ließ sich lesen."},
	textCardBkNotice:      {"The regular backup needs your attention.", "Das regelmäßige Backup braucht deine Aufmerksamkeit."},
	textCardBkSnap:        {"The list of snapshots is old.", "Die Liste der Stände ist alt."},
	textCardBkTargets:     {"The backup targets cannot be read.", "Die Backup-Ziele lassen sich nicht lesen."},
	textCardBkKeys:        {"Copies of keys are missing.", "Kopien von Schlüsseln fehlen."},
	textCardUsage:         {"The history of the usage cannot be read.", "Der Verlauf der Auslastung lässt sich nicht lesen."},
	textCardChkRead:       {"The last comparison of the program files cannot be read.", "Der letzte Vergleich der Programmdateien lässt sich nicht lesen."},
	textCardChkNever:      {"The program files are not compared yet.", "Die Programmdateien sind noch nicht verglichen."},
	textCardChkPartial:    {"The last comparison of the program files is incomplete.", "Der letzte Vergleich der Programmdateien ist unvollständig."},
	textCardChkFailed:     {"The last comparison of the program files failed.", "Der letzte Vergleich der Programmdateien ist gescheitert."},
	textCardChkStale:      {"The comparison of the program files is old.", "Der Vergleich der Programmdateien ist alt."},
}
