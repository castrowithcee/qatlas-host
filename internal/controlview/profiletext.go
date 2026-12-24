package controlview

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The texts of the pages that send a profile and of a proposal of one.
const (
	textKeyProfile    kittui.TextID = "key.ctlprofile"
	textKeyProfNext   kittui.TextID = "key.ctlprofilenext"
	textKeyProfChoose kittui.TextID = "key.ctlprofilechoose"

	textTitleCtlProfile     kittui.TextID = "title.ctlprofile"
	textLeadCtlProfile      kittui.TextID = "lead.ctlprofile"
	textTitleCtlProfileSend kittui.TextID = "title.ctlprofilesend"
	textAskProfSend         kittui.TextID = "ask.ctlprofilesend"
	textWhatProfSend        kittui.TextID = "what.ctlprofilesend"
	textProfMoreHosts       kittui.TextID = "ctlprof.morehosts"

	textFieldProfPath    kittui.TextID = "field.ctlprofilepath"
	textHintProfPath     kittui.TextID = "hint.ctlprofilepath"
	textProblemProfPath  kittui.TextID = "problem.ctlprofilepath"
	textFieldProfLayer   kittui.TextID = "field.ctlprofilelayer"
	textHintProfLayer    kittui.TextID = "hint.ctlprofilelayer"
	textProblemProfLayer kittui.TextID = "problem.ctlprofilelayer"

	textProfLayerOpen      kittui.TextID = "ctlprof.layer.open"
	textProfLayerBase      kittui.TextID = "ctlprof.layer.base"
	textProfLayerRole      kittui.TextID = "ctlprof.layer.role"
	textProfLayerDeviation kittui.TextID = "ctlprof.layer.deviation"

	textProfHostsTitle kittui.TextID = "ctlprof.hosts.title"
	textProfHostsNote  kittui.TextID = "ctlprof.hosts.note"
	textProfAllHosts   kittui.TextID = "ctlprof.hosts.all"
	textProfGroup      kittui.TextID = "ctlprof.hosts.group"
	textProfTickOne    kittui.TextID = "ctlprof.hosts.tickone"
	textProfReadRole   kittui.TextID = "ctlprof.hosts.readrole"
	textColProfile     kittui.TextID = "ctlprof.col.profile"
	textColProfFrom    kittui.TextID = "ctlprof.col.from"
	textColProfLayer   kittui.TextID = "ctlprof.col.layer"
	textColProfNote    kittui.TextID = "ctlprof.col.note"

	textProfPickTitle   kittui.TextID = "ctlprof.pick.title"
	textProfPickNote    kittui.TextID = "ctlprof.pick.note"
	textProfFromShipped kittui.TextID = "ctlprof.from.shipped"
	textProfFromRepo    kittui.TextID = "ctlprof.from.repo"
	textProfFromFile    kittui.TextID = "ctlprof.from.file"
	textProfFile        kittui.TextID = "ctlprof.file"
	textProfFileNote    kittui.TextID = "ctlprof.file.note"
	textProfNoFit       kittui.TextID = "ctlprof.nofit"
	textProfUnusable    kittui.TextID = "ctlprof.unusable"
	textProfRepoReading kittui.TextID = "ctlprof.repo.reading"
	textProfRepoFailed  kittui.TextID = "ctlprof.repo.failed"

	textProfPreviewTitle kittui.TextID = "ctlprof.preview.title"
	textProfReason       kittui.TextID = "ctlprof.reason"
	textProfReading      kittui.TextID = "ctlprof.reading"
	textProfAsking       kittui.TextID = "ctlprof.asking"
	textProfRefused      kittui.TextID = "ctlprof.refused"
	textProfRefusedNext  kittui.TextID = "ctlprof.refused.next"
	textProfNobody       kittui.TextID = "ctlprof.nobody"
	textHeadProfHosts    kittui.TextID = "ctlprof.head.hosts"
	textHeadProfText     kittui.TextID = "ctlprof.head.text"

	textProfResultTitle kittui.TextID = "ctlprof.result.title"
	textProfSending     kittui.TextID = "ctlprof.sending"
	textProfDone        kittui.TextID = "ctlprof.done"
	textProfDoneNote    kittui.TextID = "ctlprof.done.note"
	textProfAgain       kittui.TextID = "ctlprof.again"
	textProfFailed      kittui.TextID = "ctlprof.failed"
	textProfMayHave     kittui.TextID = "ctlprof.mayhave"

	textProfReady       kittui.TextID = "ctlprof.host.ready"
	textProfReadyDirect kittui.TextID = "ctlprof.host.readydirect"
	textProfDirectMeans kittui.TextID = "ctlprof.direct.means"
	textAskProfDirect   kittui.TextID = "ask.ctlprofiledirect"
	textProfWayDirect   kittui.TextID = "ctlprof.direct.way"
	textProfWayProposal kittui.TextID = "ctlprof.direct.proposalway"
	textProfDoneDirect  kittui.TextID = "ctlprof.done.direct"
	textProfRanDone     kittui.TextID = "ctlprof.ran.done"
	textProfRanRunning  kittui.TextID = "ctlprof.ran.running"
	textProfRanFailed   kittui.TextID = "ctlprof.ran.failed"
	textProfRanCounts   kittui.TextID = "ctlprof.ran.counts"
	textProfRanWaiting  kittui.TextID = "ctlprof.ran.waiting"
	textProfRanNoID     kittui.TextID = "ctlprof.ran.noid"
	textProfRanReview   kittui.TextID = "ctlprof.ran.review"
	textProfRanAsk      kittui.TextID = "ctlprof.ran.ask"
	textCtlKindRest     kittui.TextID = "ctlp.kind.profilerest"
	textProfRestNote    kittui.TextID = "ctlp.rest.note"
	textCtlDoProfile    kittui.TextID = "ctld.do.profile"
	textProfSubmitted   kittui.TextID = "ctlprof.host.submitted"
	textProfHostRefused kittui.TextID = "ctlprof.host.refused"
	textProfNotReached  kittui.TextID = "ctlprof.host.notreached"
	textProfUnclear     kittui.TextID = "ctlprof.host.unclear"
	textProfTooOld      kittui.TextID = "ctlprof.host.tooold"
	textProfTooOldNext  kittui.TextID = "ctlprof.host.tooold.next"
	textProfFormat      kittui.TextID = "ctlprof.host.format"
	textProfFormatWhy   kittui.TextID = "ctlprof.host.format.why"

	textCtlKindProfile kittui.TextID = "ctlp.kind.profile"
	textProfAligned    kittui.TextID = "ctlp.state.aligned"
	textProfPartly     kittui.TextID = "ctlp.state.partly"
	textProfNoResult   kittui.TextID = "ctlp.state.noresult"
)

var profileTexts = map[kittui.TextID]tuiparts.Pair{
	textKeyProfile:    {"send a profile", "Profil senden"},
	textKeyProfNext:   {"choose profile", "Profil wählen"},
	textKeyProfChoose: {"choose", "wählen"},

	textTitleCtlProfile:     {"Send a profile", "Profil senden"},
	textLeadCtlProfile:      {"The next page shows the text of the profile. Nothing is sent before you confirm.", "Die nächste Seite zeigt den Inhalt des Profils. Es wird nichts gesendet, bevor du bestätigst."},
	textTitleCtlProfileSend: {"Send the profile", "Profil absenden"},
	textAskProfSend:         {"Propose the profile %s for the layer %s? Hosts that get it: %d.", "Das Profil %s für die Ebene %s vorschlagen? Hosts, die es bekommen: %d."},
	textWhatProfSend: {"Nothing changes on a host until an administrator there applies the proposal. A host learns the layer, the text and your reason, nothing about the origin of the profile or other hosts.",
		"Auf einem Host ändert sich nichts, bis dort ein Admin den Vorschlag übernimmt. Ein Host erfährt die Ebene, den Text und deinen Grund, nichts über die Herkunft des Profils oder andere Hosts."},
	textProfMoreHosts: {"and %d more", "und %d weitere"},

	textFieldProfPath:    {"File", "Datei"},
	textHintProfPath:     {"The full path of a file on the computer this program runs on.", "Der volle Pfad einer Datei auf dem Rechner, auf dem dieses Programm läuft."},
	textProblemProfPath:  {"Enter the path of the file.", "Gib den Pfad der Datei an."},
	textFieldProfLayer:   {"Layer", "Ebene"},
	textHintProfLayer:    {"The profile replaces the one this layer has on the host.", "Das Profil ersetzt das, das diese Ebene auf dem Host hat."},
	textProblemProfLayer: {"Choose the layer the profile is for.", "Wähle die Ebene, für die das Profil ist."},

	textProfLayerOpen:      {"please choose", "bitte wählen"},
	textProfLayerBase:      {"Base", "Grundlage"},
	textProfLayerRole:      {"Role", "Rolle"},
	textProfLayerDeviation: {"Deviation", "Abweichung"},

	textProfHostsTitle: {"Send a profile", "Profil senden"},
	textProfHostsNote: {"Tick the hosts that get the profile. A host assigns it directly where it permits that, else it gets a proposal.",
		"Hake die Hosts an, die das Profil bekommen. Ein Host weist es direkt zu, wo er das erlaubt, sonst bekommt er einen Vorschlag."},
	textProfAllHosts: {"All that take a profile", "Alle, die ein Profil annehmen"},
	textProfGroup:    {"Group %s", "Gruppe %s"},
	textProfTickOne:  {"Tick at least one host first.", "Hake zuerst mindestens einen Host an."},
	textProfReadRole: {"This station only has the role read there. A profile needs the role propose.", "Diese Leitstelle hat dort nur die Rolle lesen. Ein Profil braucht die Rolle anfragen."},
	textColProfile:   {"Profile", "Profil"},
	textColProfFrom:  {"From", "Quelle"},
	textColProfLayer: {"Layer", "Ebene"},
	textColProfNote:  {"About", "Beschreibung"},

	textProfPickTitle:   {"Choose the profile. Ticked hosts: %d", "Profil wählen. Angehakte Hosts: %d"},
	textProfPickNote:    {"You see its text before anything is sent.", "Du siehst seinen Inhalt, bevor etwas gesendet wird."},
	textProfFromShipped: {"shipped", "mitgeliefert"},
	textProfFromRepo:    {"Git repository", "Git-Repository"},
	textProfFromFile:    {"file", "Datei"},
	textProfFile:        {"Another file", "Andere Datei"},
	textProfFileNote:    {"A file you name by its path", "Eine Datei, deren Pfad du angibst"},
	textProfNoFit:       {"it does not fit the format", "sie passt nicht zum Format"},
	textProfUnusable:    {"Cannot be sent: %s", "Lässt sich nicht senden: %s"},
	textProfRepoReading: {"Reading the Git repository for profiles.", "Das Git-Repository für Profile wird gelesen."},
	textProfRepoFailed:  {"The Git repository for profiles cannot be read. %s", "Das Git-Repository für Profile lässt sich nicht lesen. %s"},

	textProfPreviewTitle: {"Send %s", "%s senden"},
	textProfReason:       {"Reason", "Grund"},
	textProfReading:      {"Reading the profile.", "Das Profil wird gelesen."},
	textProfAsking:       {"Asking the hosts whether they take a profile.", "Die Hosts werden gefragt, ob sie ein Profil annehmen."},
	textProfRefused:      {"This profile is not sent: %s", "Dieses Profil wird nicht gesendet: %s"},
	textProfRefusedNext:  {"Correct the profile, then choose it again. A profile with a password never leaves this computer.", "Korrigiere das Profil und wähle es noch einmal. Ein Profil mit einem Passwort verlässt diesen Rechner nie."},
	textProfNobody:       {"No ticked host takes the profile now.", "Kein angehakter Host nimmt das Profil jetzt an."},
	textHeadProfHosts:    {"Hosts", "Hosts"},
	textHeadProfText:     {"Text of the profile", "Inhalt des Profils"},

	textProfResultTitle: {"Result for %s", "Ergebnis für %s"},
	textProfSending:     {"Sending the profile. Hosts: %d", "Das Profil wird gesendet. Hosts: %d"},
	textProfDone:        {"Hosts that have the proposal: %d of %d.", "Hosts mit dem Vorschlag: %d von %d."},
	textProfDoneNote:    {"Nothing changes on a host until an administrator there applies it. The view of each host shows how its proposal stands.", "Auf einem Host ändert sich nichts, bis dort ein Admin ihn übernimmt. Die Ansicht jedes Hosts zeigt den Stand seines Vorschlags."},
	textProfAgain:       {"Nothing is sent again by itself. When you try again, tick only the hosts that are missing, because each ticked host gets a new proposal.", "Nichts wird von selbst wiederholt. Hake beim nächsten Versuch nur die fehlenden Hosts an, denn jeder angehakte Host bekommt einen neuen Vorschlag."},
	textProfFailed:      {"The profile could not be sent.", "Das Profil ließ sich nicht senden."},
	textProfMayHave:     {"The hosts may have the profile already. Look at the proposals of each host before you send it again.", "Die Hosts können das Profil schon haben. Sieh dir die Vorschläge jedes Hosts an, bevor du es noch einmal sendest."},

	textProfReady:       {"takes the profile as a proposal", "nimmt das Profil als Vorschlag an"},
	textProfReadyDirect: {"assigns the profile directly, without an approval", "weist das Profil direkt zu, ohne Genehmigung"},
	textProfDirectMeans: {"Directly means: the host assigns the profile and matches updates, recipes and areas to it without an approval, also where it does not permit the group recipes. Administrators, SSH, the firewall and every other change wait for an approval there.",
		"Direkt heißt: Der Host weist das Profil zu und gleicht Updates, Recipes und Bereiche ohne Genehmigung an, auch wo er die Gruppe recipes nicht erlaubt. Admins, SSH, die Firewall und jede andere Änderung warten dort auf eine Genehmigung."},
	textAskProfDirect:   {"Send the profile %s for the layer %s? Assigned directly: %d. As a proposal: %d.", "Das Profil %s für die Ebene %s senden? Direkt zugewiesen: %d. Als Vorschlag: %d."},
	textProfWayDirect:   {"%s: directly", "%s: direkt"},
	textProfWayProposal: {"%s: as a proposal", "%s: als Vorschlag"},
	textProfDoneDirect:  {"Hosts that assigned the profile directly: %d, hosts with the proposal: %d, of %d.", "Hosts mit direkt zugewiesenem Profil: %d, mit dem Vorschlag: %d, von %d."},
	textProfRanDone:     {"assigned directly", "direkt zugewiesen"},
	textProfRanRunning:  {"still running", "läuft noch"},
	textProfRanFailed:   {"failed", "fehlgeschlagen"},
	textProfRanCounts:   {"Matched directly: %d, waiting for an approval: %d, still open: %d.", "Direkt angeglichen: %d, wartet auf Freigabe: %d, offen: %d."},
	textProfRanWaiting:  {"The waiting changes are the proposal %s.", "Die wartenden Änderungen sind der Vorschlag %s."},
	textProfRanNoID:     {"The host lists no proposal for the waiting changes yet.", "Der Host listet für die wartenden Änderungen noch keinen Vorschlag."},
	textProfRanReview:   {"An administrator of that host reviews and applies the waiting changes there.", "Ein Admin jenes Hosts prüft die wartenden Änderungen dort und übernimmt sie."},
	textProfRanAsk:      {"Do not send it again before you know. The view of that host lists the direct actions.", "Sende es nicht erneut, bevor du es weißt. Die Ansicht jenes Hosts listet die direkten Aktionen."},
	textCtlKindRest:     {"Rest of a profile for the layer %s", "Rest eines Profils für die Ebene %s"},
	textProfRestNote:    {"The profile is assigned. This proposal holds only the changes that wait for an approval.", "Das Profil ist zugewiesen. Dieser Vorschlag enthält nur die Änderungen, die auf eine Freigabe warten."},
	textCtlDoProfile:    {"assign profiles", "Profile zuweisen"},
	textProfSubmitted:   {"has the proposal %s", "hat den Vorschlag %s"},
	textProfHostRefused: {"refused", "abgewiesen"},
	textProfNotReached:  {"not reached", "nicht erreicht"},
	textProfUnclear:     {"unclear", "unklar"},
	textProfTooOld:      {"It runs an earlier release. Profiles need Qatlas Host %s or newer there.", "Dort läuft eine frühere Version. Profile brauchen dort Qatlas Host %s oder neuer."},
	textProfTooOldNext:  {"Update Qatlas Host on that host, then send the profile to it.", "Aktualisiere Qatlas Host auf dem Host und sende ihm das Profil danach."},
	textProfFormat:      {"format too new", "Format zu neu"},
	textProfFormatWhy:   {"That host reads profiles up to the format version %d.", "Der Host liest Profile bis zur Formatversion %d."},

	textCtlKindProfile: {"Profile for the layer %s", "Profil für die Ebene %s"},
	textProfAligned:    {"matched", "angeglichen"},
	textProfPartly:     {"partly matched, open differences: %d", "teilweise angeglichen, offene Abweichungen: %d"},
	textProfNoResult:   {"approved, without a result", "freigegeben, ohne Ergebnis"},
}
