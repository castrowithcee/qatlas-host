package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the actions of System > Updates.
const (
	textKeyUpdRefresh  kittui.TextID = "key.updrefresh"
	textKeyUpdInstall  kittui.TextID = "key.updinstall"
	textKeyUpdSecurity kittui.TextID = "key.updsecurity"

	textAskUpdRefresh   kittui.TextID = "ask.updrefresh"
	textAskUpdAll       kittui.TextID = "ask.updall"
	textAskUpdSecurity  kittui.TextID = "ask.updsecurity"
	textWhatUpdRefresh  kittui.TextID = "what.updrefresh"
	textWhatUpdAll      kittui.TextID = "what.updall"
	textWhatUpdSecurity kittui.TextID = "what.updsecurity"
	textWaitBounded     kittui.TextID = "what.waitbounded"
	textWaitUnbounded   kittui.TextID = "what.waitunbounded"
	textUpdMore         kittui.TextID = "updates.more"
	textUpdNothing      kittui.TextID = "updates.nothing"
)

func updatesActionEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyUpdRefresh: "refresh list", textKeyUpdInstall: "install all", textKeyUpdSecurity: "install security",
		textAskUpdRefresh:  "Refresh the list of available packages?",
		textAskUpdAll:      "Install all available updates, as listed below?",
		textAskUpdSecurity: "Install the security updates listed below?",
		textWhatUpdRefresh: "The package manager asks the package sources, over the network, which updates exist. Nothing is installed. " +
			"Its output shows here while it runs.",
		textWhatUpdAll: "The updates are installed now. This can take several minutes, and the previous versions are not kept, so it cannot be undone. " +
			"Programs that are updated may restart; some updates only take effect after the host restarts, and this page says so afterwards. " +
			"Packages that are held back stay as they are. The output of the package manager shows here while it runs.",
		textWhatUpdSecurity: "Only these packages are updated, nothing else. This can take several minutes, and the previous versions are not kept, so it cannot be undone. " +
			"Programs that are updated may restart; some updates only take effect after the host restarts, and this page says so afterwards. " +
			"The output of the package manager shows here while it runs.",
		textWaitBounded:   "If another update is running, it waits up to %d minutes for it to finish.",
		textWaitUnbounded: "If another update is running, it waits for it to finish, however long that takes.",
		textUpdMore:       "and %d more",
		textUpdNothing:    "There is nothing to install here now.",
	}
}

func updatesActionGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyUpdRefresh: "Liste auffrischen", textKeyUpdInstall: "alle einspielen", textKeyUpdSecurity: "Sicherheit einspielen",
		textAskUpdRefresh:  "Die Liste der verfügbaren Pakete auffrischen?",
		textAskUpdAll:      "Alle unten aufgeführten Updates einspielen?",
		textAskUpdSecurity: "Die unten aufgeführten Sicherheitsupdates einspielen?",
		textWhatUpdRefresh: "Die Paketverwaltung fragt die Paketquellen über das Netzwerk, welche Updates es gibt. Es wird nichts installiert. " +
			"Ihre Ausgabe erscheint hier, während sie läuft.",
		textWhatUpdAll: "Die Updates werden jetzt eingespielt. Das kann mehrere Minuten dauern, und die bisherigen Versionen bleiben nicht erhalten, deshalb lässt es sich nicht rückgängig machen. " +
			"Programme, die aktualisiert werden, starten eventuell neu. Manche Updates wirken erst nach einem Neustart des Hosts, das sagt diese Seite danach. " +
			"Zurückgehaltene Pakete bleiben, wie sie sind. Die Ausgabe der Paketverwaltung erscheint hier, während sie läuft.",
		textWhatUpdSecurity: "Nur diese Pakete werden aktualisiert, sonst nichts. Das kann mehrere Minuten dauern, und die bisherigen Versionen bleiben nicht erhalten, deshalb lässt es sich nicht rückgängig machen. " +
			"Programme, die aktualisiert werden, starten eventuell neu. Manche Updates wirken erst nach einem Neustart des Hosts, das sagt diese Seite danach. " +
			"Die Ausgabe der Paketverwaltung erscheint hier, während sie läuft.",
		textWaitBounded:   "Läuft gerade ein anderes Update, wartet sie bis zu %d Minuten darauf.",
		textWaitUnbounded: "Läuft gerade ein anderes Update, wartet sie darauf, so lange es dauert.",
		textUpdMore:       "und %d weitere",
		textUpdNothing:    "Hier gibt es jetzt nichts einzuspielen.",
	}
}
