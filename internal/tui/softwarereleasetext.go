package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of a recipe whose tool comes from its own release, which is a program and no package.
const (
	textRcpConfirming   kittui.TextID = "software.release.confirming"
	textRcpUserHint     kittui.TextID = "software.release.userhint"
	textRcpRepository   kittui.TextID = "software.release.repository"
	textRcpUser         kittui.TextID = "software.release.user"
	textRcpProgram      kittui.TextID = "software.release.program"
	textRelSayStale     kittui.TextID = "software.release.say.stale"
	textRelSayMissing   kittui.TextID = "software.release.say.missing"
	textRelSayForeign   kittui.TextID = "software.release.say.foreign"
	textRelSayInstalled kittui.TextID = "software.release.say.installed"
	textRelInstallNote  kittui.TextID = "software.release.note.install"
	textRelTakeOverNote kittui.TextID = "software.release.note.takeover"
	textRelRemoveNote   kittui.TextID = "software.release.note.remove"
)

var rcpReleaseTexts = map[kittui.TextID][2]string{
	textRcpConfirming: {"the administrator who confirms", "der Administrator, der bestätigt"},
	textRcpUserHint: {
		"The program goes to ~/.local/bin of this user and runs with the rights of this user, never of root.",
		"Das Programm kommt nach ~/.local/bin dieses Benutzers und läuft mit dessen Rechten, nie mit denen von root."},
	textRcpRepository: {"Repository", "Repository"},
	textRcpUser:       {"User", "Benutzer"},
	textRcpProgram:    {"Program", "Programm"},
	textRelSayStale: {
		"Qatlas Host still lists this tool, but its program is gone from the host. Installing it again sets it up anew.",
		"Qatlas Host führt dieses Werkzeug noch, aber sein Programm ist nicht mehr auf dem Host. Erneutes Installieren richtet es neu ein."},
	textRelSayMissing: {
		"Not installed. Installing downloads the signed release of the tool and installs its program.",
		"Nicht installiert. Installieren lädt das signierte Release des Werkzeugs und installiert sein Programm."},
	textRelSayForeign: {
		"Installed on this host without Qatlas Host. Taking it over hands it to Qatlas Host without changing the program. Until then Qatlas Host leaves it alone.",
		"Auf diesem Host ohne Qatlas Host installiert. Übernehmen übergibt es an Qatlas Host, ohne das Programm zu ändern. Bis dahin lässt Qatlas Host es in Ruhe."},
	textRelSayInstalled: {
		"Installed and led by Qatlas Host. Removing it removes only the program and manual page Qatlas Host installed. The tool updates itself.",
		"Installiert und von Qatlas Host geführt. Entfernen entfernt nur das Programm und die Handbuchseite, die Qatlas Host installiert hat. Das Werkzeug aktualisiert sich selbst."},
	textRelInstallNote: {
		"Qatlas Host downloads the signed release, checks its signature and checksum and installs the program and its manual page. It refuses to overwrite a file that is already there.",
		"Qatlas Host lädt das signierte Release, prüft Signatur und Prüfsumme und installiert das Programm und seine Handbuchseite. Eine Datei, die schon da ist, überschreibt es nicht."},
	textRelTakeOverNote: {
		"The program does not change: Qatlas Host records that it leads the tool from now on.",
		"Das Programm ändert sich nicht: Qatlas Host hält fest, dass es das Werkzeug ab jetzt führt."},
	textRelRemoveNote: {
		"Only the program and manual page that Qatlas Host installed are removed: for a tool it took over, that is nothing, and only its lead ends. " +
			"The data and settings of the tool stay.",
		"Entfernt werden nur das Programm und die Handbuchseite, die Qatlas Host installiert hat: Bei einem übernommenen Werkzeug ist das nichts, nur seine Führung endet. " +
			"Die Daten und Einstellungen des Werkzeugs bleiben."},
}

func rcpReleaseEnglish() map[kittui.TextID]string { return pickTexts(rcpReleaseTexts, 0) }
func rcpReleaseGerman() map[kittui.TextID]string  { return pickTexts(rcpReleaseTexts, 1) }
