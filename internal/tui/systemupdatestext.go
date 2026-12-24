package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of Host > Updates.
const (
	textPageUpdates  kittui.TextID = "system.page.updates"
	textColPackage   kittui.TextID = "col.package"
	textColInstalled kittui.TextID = "col.installed"
	textColStatus    kittui.TextID = "col.status"

	textUpdReading     kittui.TextID = "updates.reading"
	textUpdFailed      kittui.TextID = "updates.failed"
	textUpdUnsupported kittui.TextID = "updates.unsupported"
	textUpdEmpty       kittui.TextID = "updates.empty"
	textUpdNoList      kittui.TextID = "updates.nolist"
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

	textUpdRebootKernel kittui.TextID = "updates.rebootkernel"
	textKeyHostReboot   kittui.TextID = "key.hostreboot"
	textAskHostReboot   kittui.TextID = "ask.hostreboot"
	textHostRebootFinal kittui.TextID = "host.rebootfinal"
	textOvRebootLabel   kittui.TextID = "overview.rebootlabel"
	textOvRebootNeeded  kittui.TextID = "overview.rebootneeded"
	textOvRebootMore    kittui.TextID = "overview.rebootmore"
)

func updatesEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageUpdates:  "Updates",
		textColPackage:   "package",
		textColInstalled: "installed",
		textColStatus:    "status",

		textUpdReading:     "Reading the available updates...",
		textUpdFailed:      "The updates cannot be read: %s",
		textUpdUnsupported: "Updates are not supported on this system yet. Only systems with the package manager apt, such as Ubuntu and Debian, or dnf, such as Rocky Linux and AlmaLinux, are shown so far.",
		textUpdEmpty:       "No updates are available. The software of this host is up to date, as far as its package list knows.",
		textUpdNoList:      "The package list of the source %s is not loaded yet, so it is unknown which updates are available. This is normal on a new server. Press l to refresh the list.",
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
		textUpdReboot:      "This host needs a restart to use software that is already installed. Until then the old versions keep running. Qatlas Host restarts it by itself only when the automatic updates are set up to.",
		textUpdRebootBy:    "Asked for by: %s.",

		textUpdRebootKernel: "A newer system kernel is installed than the one that runs.",
		textKeyHostReboot:   "restart host",
		textAskHostReboot:   "Restart the host? Every service and every stack stops for a short time while it restarts, and everyone who is logged in is disconnected. They start again by themselves when the host is up.",
		textHostRebootFinal: "Runs with sudo. The host restarts one minute after you confirm. As root, 'shutdown -c' cancels it before. This cannot be undone.",
		textOvRebootLabel:   "Host restart",
		textOvRebootNeeded:  "needed",
		textOvRebootMore:    "%s and %d more",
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
		textUpdUnsupported: "Updates werden auf diesem System noch nicht unterstützt. Bisher werden nur Systeme mit der Paketverwaltung apt gezeigt, etwa Ubuntu und Debian, oder dnf, etwa Rocky Linux und AlmaLinux.",
		textUpdEmpty:       "Es sind keine Updates verfügbar. Die Software dieses Hosts ist auf dem Stand, den seine Paketliste kennt.",
		textUpdNoList:      "Die Paketliste der Quelle %s ist noch nicht geladen, daher ist nicht bekannt, welche Updates verfügbar sind. Auf einem neuen Server ist das normal. Drücken Sie l, um die Liste aufzufrischen.",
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
		textUpdReboot:      "Dieser Host braucht einen Neustart, um bereits installierte Software zu nutzen. Bis dahin laufen noch die alten Versionen. Qatlas Host startet ihn nur dann von allein neu, wenn die automatischen Updates so eingerichtet sind.",
		textUpdRebootBy:    "Verlangt von: %s.",

		textUpdRebootKernel: "Es ist ein neuerer System-Kernel installiert, als gerade läuft.",
		textKeyHostReboot:   "Host neu starten",
		textAskHostReboot:   "Den Host neu starten? Alle Dienste und alle Stacks stoppen kurz, solange er neu startet, und alle angemeldeten Personen werden getrennt. Sie starten von allein wieder, sobald der Host oben ist.",
		textHostRebootFinal: "Läuft mit sudo. Der Host startet eine Minute nach Ihrer Bestätigung neu. Als root bricht 'shutdown -c' ihn vorher ab. Das lässt sich nicht rückgängig machen.",
		textOvRebootLabel:   "Neustart des Hosts",
		textOvRebootNeeded:  "nötig",
		textOvRebootMore:    "%s und %d weitere",
	}
}
