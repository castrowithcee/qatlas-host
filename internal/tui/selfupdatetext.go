package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the update of qhost itself.
const (
	textKeySelfUpdate       kittui.TextID = "key.selfupdate"
	textTitleSelfUpdate     kittui.TextID = "title.selfupdate"
	textAskSelfUpdate       kittui.TextID = "ask.selfupdate"
	textWhatSelfUpdate      kittui.TextID = "what.selfupdate"
	textSelfUpdateRemote    kittui.TextID = "selfupdate.remote"
	textSelfUpdateNone      kittui.TextID = "selfupdate.none"
	textSelfUpdateChecking  kittui.TextID = "selfupdate.checking"
	textSelfUpdateCurrent   kittui.TextID = "selfupdate.current"
	textSelfUpdateDone      kittui.TextID = "selfupdate.done"
	textSelfUpdateRestart   kittui.TextID = "selfupdate.restart"
	textSelfUpdateInstalled kittui.TextID = "selfupdate.installed"
)

func selfUpdateEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeySelfUpdate:       "update qhost",
		textTitleSelfUpdate:     "Update qhost",
		textAskSelfUpdate:       "Update qhost from %s to %s?",
		textWhatSelfUpdate:      "The release is installed and the deploy service restarts. The running interface keeps the old version until you restart it.",
		textSelfUpdateRemote:    "This downloads a release from GitHub, so the request leaves the host.",
		textSelfUpdateNone:      "This interface cannot check for a new version.",
		textSelfUpdateChecking:  "Checking for a newer qhost…",
		textSelfUpdateCurrent:   "qhost %s is up to date, there is no newer release.",
		textSelfUpdateDone:      "qhost is now at version %s.",
		textSelfUpdateInstalled: "qhost %s is installed. Restart the interface to use it.",
		textSelfUpdateRestart:   "Restart the interface to use it. The connection to the deploy service may break for a moment while it restarts.",
	}
}

func selfUpdateGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeySelfUpdate:       "qhost aktualisieren",
		textTitleSelfUpdate:     "qhost aktualisieren",
		textAskSelfUpdate:       "qhost von %s auf %s aktualisieren?",
		textWhatSelfUpdate:      "Das Release wird installiert und der Deploy-Dienst startet neu. Die laufende Oberfläche bleibt auf der alten Version, bis du sie neu startest.",
		textSelfUpdateRemote:    "Dabei wird ein Release von GitHub geladen, die Anfrage verlässt also den Host.",
		textSelfUpdateNone:      "Diese Oberfläche kann nicht nach einer neuen Version suchen.",
		textSelfUpdateChecking:  "Suche nach einem neueren qhost…",
		textSelfUpdateCurrent:   "qhost %s ist aktuell, es gibt kein neueres Release.",
		textSelfUpdateDone:      "qhost ist jetzt auf Version %s.",
		textSelfUpdateInstalled: "qhost %s ist installiert. Starte die Oberfläche neu, um sie zu nutzen.",
		textSelfUpdateRestart:   "Starte die Oberfläche neu, um sie zu nutzen. Die Verbindung zum Deploy-Dienst kann beim Neustart kurz abbrechen.",
	}
}
