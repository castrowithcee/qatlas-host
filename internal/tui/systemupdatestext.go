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
	textUpdRebootOne   kittui.TextID = "updates.reboot.one"

	textUpdRebootKernel kittui.TextID = "updates.rebootkernel"
	textUpdRebootPlain  kittui.TextID = "updates.rebootplain"
	textKeyRebootList   kittui.TextID = "key.rebootlist"
	textTitleRebootList kittui.TextID = "title.rebootpackages"
	textUpdRebootAsk    kittui.TextID = "updates.reboot.ask"
	textUpdRebootAskOne kittui.TextID = "updates.reboot.ask.one"
	textUpdRebootWhy    kittui.TextID = "updates.reboot.why"
	textUpdRebootGroup  kittui.TextID = "updates.reboot.group"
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
		textUpdNoList:      "The package list of the source %s is not loaded yet. Press l to refresh it.",
		textUpdSecurity:    "security",
		textUpdNormal:      "update",
		textUpdHeld:        "held back: %s",
		textUpdKeptBack:    "needs other changes first",
		textUpdPhased:      "rolled out in stages",
		textUpdAge:         "Package list refreshed %s. Newer updates are not shown.",
		textUpdAgeUnknown:  "Age of the package list unknown. Newer updates are not shown.",
		textUpdAgeMinutes:  "%d minutes ago",
		textUpdAgeHours:    "%d hours ago",
		textUpdAgeDays:     "%d days ago",
		textUpdReboot:      "Restart needed for %d packages.",
		textUpdRebootOne:   "Restart needed for 1 package.",
		textUpdRebootPlain: "Restart needed to use software that is already installed.",

		textUpdRebootKernel: "Restart needed: a newer system kernel is installed than the one that runs.",
		textKeyRebootList:   "restart packages",
		textTitleRebootList: "Restart needed",
		textUpdRebootAsk:    "%d packages need a restart of the host.",
		textUpdRebootAskOne: "1 package needs a restart of the host.",
		textUpdRebootWhy:    "Until then the old versions keep running. Qatlas Host restarts the host by itself only when the automatic updates are set up to.",
		textUpdRebootGroup:  "%s (%d)",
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
		textUpdNoList:      "Die Paketliste der Quelle %s ist noch nicht geladen. Mit l auffrischen.",
		textUpdSecurity:    "Sicherheit",
		textUpdNormal:      "Update",
		textUpdHeld:        "zurückgehalten: %s",
		textUpdKeptBack:    "braucht erst andere Änderungen",
		textUpdPhased:      "schrittweise verteilt",
		textUpdAge:         "Paketliste %s aufgefrischt. Neuere Updates fehlen hier.",
		textUpdAgeUnknown:  "Alter der Paketliste unbekannt. Neuere Updates fehlen hier.",
		textUpdAgeMinutes:  "vor %d Minuten",
		textUpdAgeHours:    "vor %d Stunden",
		textUpdAgeDays:     "vor %d Tagen",
		textUpdReboot:      "Neustart nötig für %d Pakete.",
		textUpdRebootOne:   "Neustart nötig für 1 Paket.",
		textUpdRebootPlain: "Neustart nötig, um bereits installierte Software zu nutzen.",

		textUpdRebootKernel: "Neustart nötig: Ein neuerer System-Kernel ist installiert, als gerade läuft.",
		textKeyRebootList:   "Neustart-Pakete",
		textTitleRebootList: "Neustart nötig",
		textUpdRebootAsk:    "%d Pakete brauchen einen Neustart des Hosts.",
		textUpdRebootAskOne: "1 Paket braucht einen Neustart des Hosts.",
		textUpdRebootWhy:    "Bis dahin laufen die alten Versionen weiter. Qatlas Host startet den Host nur dann von allein neu, wenn die automatischen Updates so eingerichtet sind.",
		textUpdRebootGroup:  "%s (%d)",
		textKeyHostReboot:   "Host neu starten",
		textAskHostReboot:   "Den Host neu starten? Alle Dienste und alle Stacks stoppen kurz, solange er neu startet, und alle angemeldeten Personen werden getrennt. Sie starten von allein wieder, sobald der Host oben ist.",
		textHostRebootFinal: "Läuft mit sudo. Der Host startet eine Minute nach Ihrer Bestätigung neu. Als root bricht 'shutdown -c' ihn vorher ab. Das lässt sich nicht rückgängig machen.",
		textOvRebootLabel:   "Neustart des Hosts",
		textOvRebootNeeded:  "nötig",
		textOvRebootMore:    "%s und %d weitere",
	}
}
