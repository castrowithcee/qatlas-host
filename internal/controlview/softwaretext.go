package controlview

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The texts of the updates and recipes of a coupled host, proposed or run directly.
const (
	textTitleCtlDirectUpdates kittui.TextID = "title.ctldirectupdates"
	textLeadCtlDirectUpdates  kittui.TextID = "lead.ctldirectupdates"
	textFieldCtlUpdates       kittui.TextID = "field.ctlupdates"
	textHintCtlUpdates        kittui.TextID = "hint.ctlupdates"
	textCtlUpdatesAll         kittui.TextID = "ctls.updates.all"
	textCtlUpdatesSecurity    kittui.TextID = "ctls.updates.security"
	textCtlUpdatesRefresh     kittui.TextID = "ctls.updates.refresh"
	textProblemCtlSecurity    kittui.TextID = "problem.ctlsecurity"
	textCtlNoRestart          kittui.TextID = "ctls.norestart"

	textLeadCtlDirectRecipe  kittui.TextID = "lead.ctldirectrecipe"
	textCtlRecipeDirect      kittui.TextID = "ctls.recipe.direct"
	textFieldCtlRecipeDo     kittui.TextID = "field.ctlrecipedo"
	textHintCtlRecipeDo      kittui.TextID = "hint.ctlrecipedo"
	textCtlRecipeInstall     kittui.TextID = "ctls.recipe.install"
	textCtlRecipeConfigure   kittui.TextID = "ctls.recipe.configure"
	textProblemCtlNoSettings kittui.TextID = "problem.ctlnosettings"
	textProblemCtlSecret     kittui.TextID = "problem.ctlsecret"
	textTitleCtlRecipeSet    kittui.TextID = "title.ctlrecipeset"
	textLeadCtlSetInstall    kittui.TextID = "lead.ctlsetinstall"
	textLeadCtlSetConfigure  kittui.TextID = "lead.ctlsetconfigure"
	textCtlByOrder           kittui.TextID = "ctls.by.order"
	textCtlByProposal        kittui.TextID = "ctls.by.proposal"
	textCtlSetEmpty          kittui.TextID = "ctls.set.empty"
	textCtlSetReplaces       kittui.TextID = "ctls.set.replaces"
	textCtlSetKept           kittui.TextID = "ctls.set.kept"
	textCtlSetDefaults       kittui.TextID = "ctls.set.defaults"
	textCtlNeedsPorts        kittui.TextID = "ctls.needsports"

	textAskCtlRefresh        kittui.TextID = "ask.ctlrefresh"
	textAskCtlRecipeSet      kittui.TextID = "ask.ctlrecipeset"
	textAskCtlDirectUpdates  kittui.TextID = "ask.ctldirectupdates"
	textAskCtlDirectSecurity kittui.TextID = "ask.ctldirectsecurity"
	textAskCtlDirectRefresh  kittui.TextID = "ask.ctldirectrefresh"
	textAskCtlDirectRecipe   kittui.TextID = "ask.ctldirectrecipe"
	textAskCtlDirectSet      kittui.TextID = "ask.ctldirectset"

	textCtlDoUpgrade     kittui.TextID = "ctls.do.upgrade"
	textCtlDoSecurity    kittui.TextID = "ctls.do.security"
	textCtlDoRefresh     kittui.TextID = "ctls.do.refresh"
	textCtlDoInstall     kittui.TextID = "ctls.do.install"
	textCtlDoConfigure   kittui.TextID = "ctls.do.configure"
	textCtlKindSecurity  kittui.TextID = "ctlp.kind.security"
	textCtlKindRefresh   kittui.TextID = "ctlp.kind.refresh"
	textCtlKindRecipeSet kittui.TextID = "ctlp.kind.recipeset"

	textCtlReasonChanged kittui.TextID = "ctls.reason.changed"
	textCtlReasonRefused kittui.TextID = "ctls.reason.refused"
	textCtlReasonNothing kittui.TextID = "ctls.reason.nothing"
	textCtlLeftPorts     kittui.TextID = "ctls.left.ports"
	textCtlLeftRestart   kittui.TextID = "ctls.left.restart"
)

// softwareTexts are those texts in English and German.
var softwareTexts = map[kittui.TextID]tuiparts.Pair{
	textTitleCtlDirectUpdates: {"Install updates", "Updates einspielen"},
	textLeadCtlDirectUpdates:  {"Installs updates directly, because the host permits it. The reason only goes with a proposal.", "Spielt Updates direkt ein, weil der Host es erlaubt. Der Grund geht nur mit einem Vorschlag mit."},
	textFieldCtlUpdates:       {"Updates", "Updates"},
	textHintCtlUpdates:        {"The host is never restarted.", "Der Host wird nie neu gestartet."},
	textCtlUpdatesAll:         {"all updates", "alle Updates"},
	textCtlUpdatesSecurity:    {"security updates only", "nur Sicherheitsupdates"},
	textCtlUpdatesRefresh:     {"only refresh the package list", "nur die Paketliste auffrischen"},
	textProblemCtlSecurity:    {"Security updates alone run only where the host permits it, and it does not permit it now. Nothing was sent.", "Sicherheitsupdates allein laufen nur, wo der Host es erlaubt, und das tut er gerade nicht. Es wurde nichts gesendet."},
	textCtlNoRestart:          {"The host is not restarted.", "Der Host wird nicht neu gestartet."},

	textLeadCtlDirectRecipe:  {"Installs a software recipe or sets up the one on the host. Recipes marked as direct run without an approval, every other one becomes a proposal.", "Installiert ein Software-Rezept oder stellt das auf dem Host ein. Als direkt markierte Rezepte laufen ohne Genehmigung, jedes andere wird ein Vorschlag."},
	textCtlRecipeDirect:      {"%s (direct)", "%s (direkt)"},
	textFieldCtlRecipeDo:     {"Action", "Aktion"},
	textHintCtlRecipeDo:      {"Set up changes the settings of the recipe that is installed on the host.", "Einstellen ändert die Einstellungen des Rezepts, das auf dem Host installiert ist."},
	textCtlRecipeInstall:     {"install", "installieren"},
	textCtlRecipeConfigure:   {"set up", "einstellen"},
	textProblemCtlNoSettings: {"%s has no settings to change from here.", "%s hat keine Einstellungen, die sich von hier ändern lassen."},
	textProblemCtlSecret:     {"%s needs or makes a secret when it is installed, so an administrator installs it on the host.", "%s braucht oder erzeugt beim Installieren ein Geheimnis, deshalb installiert es ein Admin auf dem Host."},
	textTitleCtlRecipeSet:    {"Settings of a recipe", "Einstellungen eines Rezepts"},
	textLeadCtlSetInstall:    {"The settings %s is installed with. An empty field takes its default.", "Die Einstellungen, mit denen %s installiert wird. Ein leeres Feld nimmt seine Voreinstellung."},
	textLeadCtlSetConfigure:  {"This station does not know what is set for %s on the host now. The fields show the defaults, and what you save replaces every setting there.", "Diese Leitstelle weiß nicht, was für %s auf dem Host gerade eingestellt ist. Die Felder zeigen die Voreinstellungen, und was du speicherst, ersetzt dort jede Einstellung."},
	textCtlByOrder:           {"It runs directly, because the host permits it.", "Es läuft direkt, weil der Host es erlaubt."},
	textCtlByProposal:        {"It becomes a proposal.", "Es wird ein Vorschlag."},
	textCtlSetEmpty:          {"empty", "leer"},
	textCtlSetReplaces:       {"These values replace every setting on the host, whatever is set there now. Secrets stay as they are.", "Diese Werte ersetzen jede Einstellung auf dem Host, was auch immer dort gerade gilt. Geheimnisse bleiben, wie sie sind."},
	textCtlSetKept:           {"This setting stays as it is there and is changed on the host itself: %s.", "Diese Einstellung bleibt dort, wie sie ist, und wird auf dem Host selbst geändert: %s."},
	textCtlSetDefaults:       {"Every setting not named here takes its default.", "Jede hier nicht genannte Einstellung nimmt ihre Voreinstellung."},
	textCtlNeedsPorts:        {"It needs %s open on the host. No port is opened.", "Es braucht %s offen auf dem Host. Kein Port wird geöffnet."},

	textAskCtlRefresh:        {"Propose to %s to refresh the package list?", "Dem Host %s vorschlagen, die Paketliste aufzufrischen?"},
	textAskCtlRecipeSet:      {"Propose to %s to set up the recipe %s?", "Dem Host %s vorschlagen, das Rezept %s einzustellen?"},
	textAskCtlDirectUpdates:  {"Install all available updates on %s now?", "Auf %s jetzt alle verfügbaren Updates einspielen?"},
	textAskCtlDirectSecurity: {"Install the security updates on %s now?", "Auf %s jetzt die Sicherheitsupdates einspielen?"},
	textAskCtlDirectRefresh:  {"Refresh the package list of %s now?", "Die Paketliste von %s jetzt auffrischen?"},
	textAskCtlDirectRecipe:   {"Install the recipe %s on %s now?", "Das Rezept %s auf %s jetzt installieren?"},
	textAskCtlDirectSet:      {"Set up the recipe %s on %s now?", "Das Rezept %s auf %s jetzt einstellen?"},

	textCtlDoUpgrade:     {"install all updates", "alle Updates einspielen"},
	textCtlDoSecurity:    {"install security updates", "Sicherheitsupdates einspielen"},
	textCtlDoRefresh:     {"refresh the package list", "Paketliste auffrischen"},
	textCtlDoInstall:     {"install some recipes", "einige Rezepte installieren"},
	textCtlDoConfigure:   {"set up some recipes", "einige Rezepte einstellen"},
	textCtlKindSecurity:  {"Install the security updates", "Die Sicherheitsupdates einspielen"},
	textCtlKindRefresh:   {"Refresh the package list", "Die Paketliste auffrischen"},
	textCtlKindRecipeSet: {"Set up the recipe %s", "Das Rezept %s einstellen"},

	textCtlReasonChanged: {"A file it would write was changed by hand on the host, so nothing was changed. An administrator there decides.", "Eine Datei, die es schreiben würde, wurde auf dem Host von Hand geändert, deshalb blieb alles, wie es war. Ein Admin dort entscheidet."},
	textCtlReasonRefused: {"A rule or the state of the host refuses it, so nothing was changed. Why is shown on that host only.", "Eine Regel oder der Zustand des Hosts lässt es nicht zu, deshalb blieb alles, wie es war. Warum, zeigt nur dieser Host."},
	textCtlReasonNothing: {"There was nothing to do.", "Es gab nichts zu tun."},
	textCtlLeftPorts:     {"It needs %s open on the host. No port was opened, an administrator there does that.", "Es braucht %s offen auf dem Host. Kein Port wurde geöffnet, das macht ein Admin dort."},
	textCtlLeftRestart:   {"The host needed a restart afterwards to use the updates. Only an administrator there restarts it.", "Der Host brauchte danach einen Neustart, um die Updates zu nutzen. Nur ein Admin dort startet ihn neu."},
}
