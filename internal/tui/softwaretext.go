package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the Software area.
const (
	textAreaSoftware       kittui.TextID = "area.software"
	textColRecipe          kittui.TextID = "software.col.recipe"
	textColRcpState        kittui.TextID = "software.col.state"
	textColRcpVersion      kittui.TextID = "software.col.version"
	textColRcpSummary      kittui.TextID = "software.col.summary"
	textRcpMissing         kittui.TextID = "software.st.missing"
	textRcpForeign         kittui.TextID = "software.st.foreign"
	textRcpPartial         kittui.TextID = "software.st.partial"
	textRcpInstalled       kittui.TextID = "software.st.installed"
	textRcpTakenOver       kittui.TextID = "software.st.takenover"
	textRcpStale           kittui.TextID = "software.st.stale"
	textRcpEmpty           kittui.TextID = "software.empty"
	textRcpReading         kittui.TextID = "software.reading"
	textRcpFailed          kittui.TextID = "software.failed"
	textRcpStaleRead       kittui.TextID = "software.staleread"
	textRcpTooOld          kittui.TextID = "software.tooold"
	textRcpPackages        kittui.TextID = "software.packages"
	textRcpVersions        kittui.TextID = "software.versions"
	textRcpFiles           kittui.TextID = "software.files"
	textRcpServices        kittui.TextID = "software.services"
	textRcpSettings        kittui.TextID = "software.settings"
	textRcpSayStale        kittui.TextID = "software.say.stale"
	textRcpSayNoSource     kittui.TextID = "software.say.nosource"
	textRcpSayStack        kittui.TextID = "software.say.stack"
	textRcpSayMissing      kittui.TextID = "software.say.missing"
	textRcpSayPartial      kittui.TextID = "software.say.partial"
	textRcpSayForeign      kittui.TextID = "software.say.foreign"
	textRcpSayTakenOver    kittui.TextID = "software.say.takenover"
	textRcpSayInstalled    kittui.TextID = "software.say.installed"
	textRcpSayStackLed     kittui.TextID = "software.say.stackled"
	textRcpSecret          kittui.TextID = "software.secret"
	textRcpDefault         kittui.TextID = "software.default"
	textRcpUnset           kittui.TextID = "software.unset"
	textKeyRcpInstall      kittui.TextID = "key.rcpinstall"
	textKeyRcpTakeOver     kittui.TextID = "key.rcptakeover"
	textKeyRcpConfigure    kittui.TextID = "key.rcpconfigure"
	textKeyRcpRemove       kittui.TextID = "key.rcpremove"
	textAskRcpInstall      kittui.TextID = "ask.rcp.install"
	textAskRcpTakeOver     kittui.TextID = "ask.rcp.takeover"
	textAskRcpConfigure    kittui.TextID = "ask.rcp.configure"
	textAskRcpRemove       kittui.TextID = "ask.rcp.remove"
	textTitleRecipe        kittui.TextID = "title.recipe"
	textLeadRecipe         kittui.TextID = "software.lead"
	textLeadRecipeSecret   kittui.TextID = "software.lead.secret"
	textRcpGone            kittui.TextID = "software.gone"
	textRcpEnableDeploy    kittui.TextID = "software.enabledeploy"
	textRcpInstallNote     kittui.TextID = "software.note.install"
	textRcpTakeOverNote    kittui.TextID = "software.note.takeover"
	textRcpConfigureNote   kittui.TextID = "software.note.configure"
	textRcpRemoveNote      kittui.TextID = "software.note.remove"
	textRcpRemoveStackNote kittui.TextID = "software.note.removestack"
	textRcpChange          kittui.TextID = "software.change"
	textRcpVaultFirst      kittui.TextID = "software.vaultfirst"
)

func softwareEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAreaSoftware:  "Software",
		textColRecipe:     "Recipe",
		textColRcpState:   "State",
		textColRcpVersion: "Version",
		textColRcpSummary: "Description",
		textRcpMissing:    "missing",
		textRcpForeign:    "present",
		textRcpPartial:    "partly present",
		textRcpInstalled:  "installed",
		textRcpTakenOver:  "taken over",
		textRcpStale:      "gone, still listed",
		textRcpEmpty:      "This build of Qatlas Host has no recipes.",
		textRcpReading:    "Reading the recipes and what this host has of them…",
		textRcpFailed:     "The recipes could not be read: %s",
		textRcpStaleRead:  "The recipes could not be read again just now. What is shown is from the last time it worked.",
		textRcpTooOld:     "%s is older than %s, which the tool needs. Qatlas Host reports this and changes nothing.",
		textRcpPackages:   "Packages",
		textRcpVersions:   "Installed",
		textRcpFiles:      "Files",
		textRcpServices:   "Services",
		textRcpSettings:   "Settings",
		textRcpSayStale:   "Qatlas Host still lists this tool, but its packages are gone from the host. Installing it again sets it up anew.",
		textRcpSayNoSource: "Not installed. Qatlas Host cannot install it on this system: its packages are not in the package sources here. " +
			"Install it yourself, then take it over here.",
		textRcpSayStack:     "Not installed. It runs as a container: installing creates the stack %s in the deployment, with updates, rollback and backups like every stack.",
		textRcpSayMissing:   "Not installed. Installing adds its packages, writes its files and starts its services.",
		textRcpSayPartial:   "Some of its packages are installed, for example a library other tools share. Installing adds the missing ones and leaves the others as they are.",
		textRcpSayForeign:   "Installed on this host without Qatlas Host. Taking it over hands it to Qatlas Host without changing a package. Until then Qatlas Host leaves it alone.",
		textRcpSayTakenOver: "It was here before Qatlas Host and is led by Qatlas Host since it was taken over. Removing it only ends that lead.",
		textRcpSayInstalled: "Installed and led by Qatlas Host. Removing it removes only the packages Qatlas Host installed.",
		textRcpSayStackLed:  "Runs as the stack %s and is led by Qatlas Host. Removing it stops the stack. Its volumes and data stay.",
		textRcpSecret:       "secret, kept in the vault and never shown",
		textRcpDefault:      "%s (default)",
		textRcpUnset:        "not set",
	}
}

func recipeActEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyRcpInstall:    "install",
		textKeyRcpTakeOver:   "take over",
		textKeyRcpConfigure:  "settings",
		textKeyRcpRemove:     "remove",
		textAskRcpInstall:    "Install %s?",
		textAskRcpTakeOver:   "Hand %s to Qatlas Host?",
		textAskRcpConfigure:  "Apply the new settings of %s?",
		textAskRcpRemove:     "Remove %s?",
		textTitleRecipe:      "Settings of %s",
		textLeadRecipe:       "%s is set up with these settings. Saving shows what changes and the exact commands before anything runs.",
		textLeadRecipeSecret: "A secret is never shown: leave its field empty to keep what the vault holds.",
		textRcpGone:          "The recipe is no longer there. Read the page again with R.",
		textRcpEnableDeploy:  "This host has no deploy service yet: Qatlas Host sets it up and turns Deployment on first, as part of this change.",
		textRcpInstallNote:   "Qatlas Host installs only the missing packages, writes the files of the recipe and starts its services. It refuses to overwrite a file that is already there.",
		textRcpTakeOverNote:  "No package changes: Qatlas Host records that it leads the tool from now on and, where the recipe says so, merges its settings into the configuration.",
		textRcpConfigureNote: "Qatlas Host writes the files of the recipe again with the new settings and restarts its services:",
		textRcpRemoveNote: "Only what Qatlas Host installed is removed: for a tool it took over, that is nothing, and only its lead ends. " +
			"Configuration files and package sources that Qatlas Host wrote stay.",
		textRcpRemoveStackNote: "The stack stops and leaves the deployment. Its volumes and the data in its folder stay.",
		textRcpChange:          "%s: %s → %s",
		textRcpVaultFirst:      "The secret settings %s go to the vault of the host service first, on standard input. They never appear in a command or a log.",
	}
}

func softwareGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAreaSoftware:  "Software",
		textColRecipe:     "Rezept",
		textColRcpState:   "Stand",
		textColRcpVersion: "Version",
		textColRcpSummary: "Beschreibung",
		textRcpMissing:    "fehlt",
		textRcpForeign:    "vorhanden",
		textRcpPartial:    "teilweise vorhanden",
		textRcpInstalled:  "installiert",
		textRcpTakenOver:  "übernommen",
		textRcpStale:      "weg, noch geführt",
		textRcpEmpty:      "Diese Version von Qatlas Host hat keine Rezepte.",
		textRcpReading:    "Lese die Rezepte und was dieser Host davon hat …",
		textRcpFailed:     "Die Rezepte ließen sich nicht lesen: %s",
		textRcpStaleRead:  "Die Rezepte ließen sich gerade nicht neu lesen. Gezeigt wird der Stand vom letzten erfolgreichen Lesen.",
		textRcpTooOld:     "%s ist älter als %s, was das Werkzeug braucht. Qatlas Host meldet das und ändert nichts.",
		textRcpPackages:   "Pakete",
		textRcpVersions:   "Installiert",
		textRcpFiles:      "Dateien",
		textRcpServices:   "Dienste",
		textRcpSettings:   "Einstellungen",
		textRcpSayStale:   "Qatlas Host führt dieses Werkzeug noch, aber seine Pakete sind nicht mehr auf dem Host. Erneutes Installieren richtet es neu ein.",
		textRcpSayNoSource: "Nicht installiert. Qatlas Host kann es auf diesem System nicht installieren: Seine Pakete sind nicht in den Paketquellen hier. " +
			"Installiere es selbst und übernimm es dann hier.",
		textRcpSayStack:     "Nicht installiert. Es läuft als Container: Installieren legt den Stack %s im Deployment an, mit Updates, Rollback und Backups wie jeder Stack.",
		textRcpSayMissing:   "Nicht installiert. Installieren fügt seine Pakete hinzu, schreibt seine Dateien und startet seine Dienste.",
		textRcpSayPartial:   "Einige seiner Pakete sind installiert, etwa eine Bibliothek, die andere Werkzeuge teilen. Installieren ergänzt die fehlenden und lässt die anderen, wie sie sind.",
		textRcpSayForeign:   "Auf diesem Host ohne Qatlas Host installiert. Übernehmen übergibt es an Qatlas Host, ohne ein Paket zu ändern. Bis dahin lässt Qatlas Host es in Ruhe.",
		textRcpSayTakenOver: "Es war vor Qatlas Host da und wird von Qatlas Host geführt, seit es übernommen wurde. Entfernen beendet nur diese Führung.",
		textRcpSayInstalled: "Installiert und von Qatlas Host geführt. Entfernen entfernt nur die Pakete, die Qatlas Host installiert hat.",
		textRcpSayStackLed:  "Läuft als Stack %s und wird von Qatlas Host geführt. Entfernen stoppt den Stack, seine Volumes und Daten bleiben.",
		textRcpSecret:       "geheim, im Tresor und nie angezeigt",
		textRcpDefault:      "%s (Standard)",
		textRcpUnset:        "nicht gesetzt",
	}
}

func recipeActGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyRcpInstall:    "installieren",
		textKeyRcpTakeOver:   "übernehmen",
		textKeyRcpConfigure:  "Einstellungen",
		textKeyRcpRemove:     "entfernen",
		textAskRcpInstall:    "%s installieren?",
		textAskRcpTakeOver:   "%s an Qatlas Host übergeben?",
		textAskRcpConfigure:  "Die neuen Einstellungen von %s anwenden?",
		textAskRcpRemove:     "%s entfernen?",
		textTitleRecipe:      "Einstellungen von %s",
		textLeadRecipe:       "%s wird mit diesen Einstellungen eingerichtet. Speichern zeigt, was sich ändert, und die genauen Befehle, bevor etwas läuft.",
		textLeadRecipeSecret: "Ein Geheimnis wird nie angezeigt: Lass sein Feld leer, um zu behalten, was der Tresor hält.",
		textRcpGone:          "Das Rezept ist nicht mehr da. Lies die Seite mit R neu.",
		textRcpEnableDeploy:  "Dieser Host hat noch keinen Deploy-Dienst: Qatlas Host richtet ihn als Teil dieser Änderung zuerst ein und schaltet Deployment ein.",
		textRcpInstallNote:   "Qatlas Host installiert nur die fehlenden Pakete, schreibt die Dateien des Rezepts und startet seine Dienste. Eine Datei, die schon da ist, überschreibt es nicht.",
		textRcpTakeOverNote:  "Kein Paket ändert sich: Qatlas Host hält fest, dass es das Werkzeug ab jetzt führt, und führt, wo das Rezept es vorsieht, seine Einstellungen in die Konfiguration ein.",
		textRcpConfigureNote: "Qatlas Host schreibt die Dateien des Rezepts mit den neuen Einstellungen neu und startet seine Dienste neu:",
		textRcpRemoveNote: "Entfernt wird nur, was Qatlas Host installiert hat: Bei einem übernommenen Werkzeug ist das nichts, nur seine Führung endet. " +
			"Konfigurationsdateien und Paketquellen, die Qatlas Host geschrieben hat, bleiben.",
		textRcpRemoveStackNote: "Der Stack stoppt und verlässt das Deployment. Seine Volumes und die Daten in seinem Ordner bleiben.",
		textRcpChange:          "%s: %s → %s",
		textRcpVaultFirst:      "Die geheimen Einstellungen %s gehen zuerst über die Standardeingabe in den Tresor des Host-Dienstes. Sie stehen nie in einem Befehl oder Log.",
	}
}
