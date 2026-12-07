package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of System > Updates.
const (
	textPageUpdates  kittui.TextID = "system.page.updates"
	textColPackage   kittui.TextID = "col.package"
	textColInstalled kittui.TextID = "col.installed"
	textColStatus    kittui.TextID = "col.status"

	textUpdReading     kittui.TextID = "updates.reading"
	textUpdFailed      kittui.TextID = "updates.failed"
	textUpdUnsupported kittui.TextID = "updates.unsupported"
	textUpdEmpty       kittui.TextID = "updates.empty"
	textUpdSecurity    kittui.TextID = "updates.security"
	textUpdNormal      kittui.TextID = "updates.normal"
	textUpdHeld        kittui.TextID = "updates.held"
	textUpdKeptBack    kittui.TextID = "updates.keptback"
	textUpdPhased      kittui.TextID = "updates.phased"
	textUpdAge         kittui.TextID = "updates.age"
	textUpdAgeUnknown  kittui.TextID = "updates.ageunknown"
	textUpdAgeMinutes  kittui.TextID = "updates.age.minutes"
	textUpdAgeHours    kittui.TextID = "updates.age.hours"
	textUpdAgeDays     kittui.TextID = "updates.age.days"
	textUpdReboot      kittui.TextID = "updates.reboot"
	textUpdRebootBy    kittui.TextID = "updates.rebootby"
)

func updatesEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageUpdates:  "Updates",
		textColPackage:   "package",
		textColInstalled: "installed",
		textColStatus:    "status",

		textUpdReading:     "Reading the available updates...",
		textUpdFailed:      "The updates cannot be read: %s",
		textUpdUnsupported: "Updates are not supported on this system yet. Only systems with the package manager apt, such as Ubuntu and Debian, are shown so far.",
		textUpdEmpty:       "No updates are available. The software of this host is up to date, as far as its package list knows.",
		textUpdSecurity:    "security",
		textUpdNormal:      "update",
		textUpdHeld:        "held back: %s",
		textUpdKeptBack:    "needs other changes first",
		textUpdPhased:      "rolled out in stages",
		textUpdAge:         "The list of packages was refreshed %s. Updates that came out since are not shown.",
		textUpdAgeUnknown:  "It is not known when the list of packages was refreshed. Updates that came out since are not shown.",
		textUpdAgeMinutes:  "%d minutes ago",
		textUpdAgeHours:    "%d hours ago",
		textUpdAgeDays:     "%d days ago",
		textUpdReboot:      "This host needs a restart to use software that is already installed. qhost does not restart it.",
		textUpdRebootBy:    "Asked for by: %s.",
	}
}

func updatesGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageUpdates:  "Updates",
		textColPackage:   "Paket",
		textColInstalled: "installiert",
		textColStatus:    "Status",

		textUpdReading:     "Die verfügbaren Updates werden gelesen...",
		textUpdFailed:      "Die Updates lassen sich nicht lesen: %s",
		textUpdUnsupported: "Updates werden auf diesem System noch nicht unterstützt. Bisher werden nur Systeme mit der Paketverwaltung apt gezeigt, etwa Ubuntu und Debian.",
		textUpdEmpty:       "Es sind keine Updates verfügbar. Die Software dieses Hosts ist auf dem Stand, den seine Paketliste kennt.",
		textUpdSecurity:    "Sicherheit",
		textUpdNormal:      "Update",
		textUpdHeld:        "zurückgehalten: %s",
		textUpdKeptBack:    "braucht erst andere Änderungen",
		textUpdPhased:      "schrittweise verteilt",
		textUpdAge:         "Die Paketliste wurde %s aufgefrischt. Updates, die seitdem erschienen sind, fehlen hier.",
		textUpdAgeUnknown:  "Es ist nicht bekannt, wann die Paketliste aufgefrischt wurde. Updates, die seitdem erschienen sind, fehlen hier.",
		textUpdAgeMinutes:  "vor %d Minuten",
		textUpdAgeHours:    "vor %d Stunden",
		textUpdAgeDays:     "vor %d Tagen",
		textUpdReboot:      "Dieser Host braucht einen Neustart, um bereits installierte Software zu nutzen. qhost startet ihn nicht neu.",
		textUpdRebootBy:    "Verlangt von: %s.",
	}
}
