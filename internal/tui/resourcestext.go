package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/resourcealert"
)

// The texts of the page Alerts of Monitoring and of its line in the Overview.
const (
	textPageResources    kittui.TextID = "page.resources"
	textColResource      kittui.TextID = "col.resource"
	textColResWarning    kittui.TextID = "col.reswarning"
	textColResCritical   kittui.TextID = "col.rescritical"
	textColResHold       kittui.TextID = "col.reshold"
	textResEmpty         kittui.TextID = "res.empty"
	textResReading       kittui.TextID = "res.reading"
	textResFailed        kittui.TextID = "res.failed"
	textResIntro         kittui.TextID = "res.intro"
	textResDays          kittui.TextID = "res.days"
	textResDisk          kittui.TextID = "res.disk"
	textResInodes        kittui.TextID = "res.inodes"
	textResMemory        kittui.TextID = "res.memory"
	textResLoad          kittui.TextID = "res.load"
	textResForecast      kittui.TextID = "res.forecast"
	textResAboutDisk     kittui.TextID = "res.about.disk"
	textResAboutInodes   kittui.TextID = "res.about.inodes"
	textResAboutMemory   kittui.TextID = "res.about.memory"
	textResAboutLoad     kittui.TextID = "res.about.load"
	textResAboutForecast kittui.TextID = "res.about.forecast"

	textTitleResources   kittui.TextID = "title.resources"
	textTitleResAsk      kittui.TextID = "title.resask"
	textLeadResRule      kittui.TextID = "lead.resrule"
	textLeadResForecast  kittui.TextID = "lead.resforecast"
	textFieldResWarning  kittui.TextID = "field.reswarning"
	textFieldResCritical kittui.TextID = "field.rescritical"
	textFieldResHold     kittui.TextID = "field.reshold"
	textFieldResForecast kittui.TextID = "field.resforecast"
	textFieldResDays     kittui.TextID = "field.resdays"
	textHintResPercent   kittui.TextID = "hint.respercent"
	textHintResLoad      kittui.TextID = "hint.resload"
	textHintResHold      kittui.TextID = "hint.reshold"
	textHintResForecast  kittui.TextID = "hint.resforecast"
	textHintResDays      kittui.TextID = "hint.resdays"
	textResBadValue      kittui.TextID = "res.badvalue"
	textResNothing       kittui.TextID = "res.nothing"
	textResSaved         kittui.TextID = "res.saved"
	textAskResources     kittui.TextID = "ask.resources"
	textWhatResources    kittui.TextID = "what.resources"
	textOvResLabel       kittui.TextID = "overview.reslabel"
	textOvResUsed        kittui.TextID = "overview.resused"
	textOvResForecast    kittui.TextID = "overview.resforecast"
	textOvResWarning     kittui.TextID = "overview.reswarning"
	textOvResCritical    kittui.TextID = "overview.rescritical"
)

var resourceNames = map[resourcealert.Kind]kittui.TextID{resourcealert.KindDisk: textResDisk, resourcealert.KindInodes: textResInodes,
	resourcealert.KindMemory: textResMemory, resourcealert.KindLoad: textResLoad, resourcealert.KindForecast: textResForecast}

var resourceTexts = map[resourcealert.Kind]kittui.TextID{resourcealert.KindDisk: textResAboutDisk, resourcealert.KindInodes: textResAboutInodes,
	resourcealert.KindMemory: textResAboutMemory, resourcealert.KindLoad: textResAboutLoad, resourcealert.KindForecast: textResAboutForecast}

func resourcesEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageResources:  "Alerts",
		textColResource:    "Watched",
		textColResWarning:  "Warning",
		textColResCritical: "Critical",
		textColResHold:     "Held for",
		textResEmpty:       "No settings to show.",
		textResReading:     "Reading the settings from the host service...",
		textResFailed:      "The settings could not be read from the host service: %s",
		textResIntro: "The host service measures every 10 seconds. A level applies only after a value stayed beyond its threshold for the time in Held for, " +
			"and ends after it stayed below as long, so a short peak does not alarm. Critical goes to the channels of the host at once, a warning " +
			"through their collection (it may wait a few minutes), and a message tells when a situation ends. {enter} changes the marked row with sudo.",
		textResDays:     "under %d days",
		textResDisk:     "Disk space",
		textResInodes:   "Inodes",
		textResMemory:   "Memory with swap",
		textResLoad:     "CPU load",
		textResForecast: "Disk forecast",
		textResAboutDisk: "The used share of every file system, each on its own, such as /srv. A full disk stops databases and containers from writing. " +
			"Warning and critical each apply once the share stayed at or above the threshold for the time held.",
		textResAboutInodes: "Every file and folder uses one inode, and a file system holds a fixed number of them. It can be full of many small files while " +
			"much space is free, and then nothing new can be created. Measured per file system like disk space.",
		textResAboutMemory: "RAM and swap together. When both run out, the kernel ends programs. The Overview names the ones it ended. " +
			"Swap in use means the host already lacks memory, so the share counts both.",
		textResAboutLoad: "The load of the last minute divided by the number of CPU cores. 1x means every core is busy, 1.5x means work waits for a core. " +
			"A peak of a few minutes is normal, so the default holds for 15 minutes.",
		textResAboutForecast: "Every hour the host service estimates from the hourly history of each file system, by its trend of the last two weeks, in how many days it is full. " +
			"Short peaks do not move it. It warns below the number of days set here, needs two days of history and rests while the usage history is off (Settings > General).",
		textTitleResources:   "Alert: %s",
		textTitleResAsk:      "Alerts",
		textLeadResRule:      "Saved with sudo qhost host resource-alert-settings set. The host service follows at once. The warning must stay below the critical value.",
		textLeadResForecast:  "Saved with sudo qhost host resource-alert-settings set. The host service follows at once.",
		textFieldResWarning:  "Warning at",
		textFieldResCritical: "Critical at",
		textFieldResHold:     "Held for",
		textFieldResForecast: "Forecast",
		textFieldResDays:     "Warn under (days)",
		textHintResPercent:   "Percent used, above 0 and at most 100, for example 85.",
		textHintResLoad:      "A multiple of the number of cores, for example 1.5.",
		textHintResHold:      "How long the value must stay beyond the threshold, 0s to 24h, for example 10m or 1h30m.",
		textHintResForecast:  "on warns before a disk fills up, off leaves the forecast out.",
		textHintResDays:      "Warns when a disk is forecast to fill up within this many days, 1 to 90.",
		textResBadValue:      "%s is not valid: %s",
		textResNothing:       "Nothing changed.",
		textResSaved:         "The alert settings are saved.",
		textAskResources:     "Change the alert settings of %s?",
		textWhatResources:    "The host service follows at once. Situations that stand now are judged by the new thresholds from the next measurement.",
		textOvResUsed:        "%s at %s (limit %s), since %s",
		textOvResForecast:    "disk %s full in %s days (limit %s), since %s",
		textOvResWarning:     "warning",
		textOvResCritical:    "critical",
	}
}

func resourcesGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageResources:  "Alarme",
		textColResource:    "Überwacht",
		textColResWarning:  "Warnung",
		textColResCritical: "Kritisch",
		textColResHold:     "Dauer",
		textResEmpty:       "Keine Einstellungen zu zeigen.",
		textResReading:     "Die Einstellungen werden vom Host-Dienst gelesen...",
		textResFailed:      "Die Einstellungen konnten nicht vom Host-Dienst gelesen werden: %s",
		textResIntro: "Der Host-Dienst misst alle 10 Sekunden. Eine Stufe gilt erst, wenn ein Wert so lange über seiner Schwelle blieb, wie unter Dauer steht, " +
			"und endet, wenn er ebenso lange darunter blieb, so löst eine kurze Spitze keinen Alarm aus. Kritisch geht sofort an die Kanäle des Hosts, " +
			"eine Warnung über deren Sammelstelle (sie kann einige Minuten warten), und eine Nachricht sagt, wenn eine Lage endet. {enter} ändert die markierte Zeile mit sudo.",
		textResDays:     "unter %d Tagen",
		textResDisk:     "Plattenplatz",
		textResInodes:   "Inodes",
		textResMemory:   "Speicher mit Swap",
		textResLoad:     "CPU-Last",
		textResForecast: "Plattenvorhersage",
		textResAboutDisk: "Der belegte Anteil jedes Dateisystems, je für sich, etwa /srv. Eine volle Platte hindert Datenbanken und Container am Schreiben. " +
			"Warnung und kritisch gelten je, sobald der Anteil so lange wie unter Dauer an der Schwelle oder darüber blieb.",
		textResAboutInodes: "Jede Datei und jeder Ordner belegt einen Inode, und ein Dateisystem hat nur eine feste Zahl davon. Es kann voll von vielen kleinen " +
			"Dateien sein, obwohl viel Platz frei ist, und dann lässt sich nichts Neues anlegen. Gemessen je Dateisystem wie der Plattenplatz.",
		textResAboutMemory: "Arbeitsspeicher und Swap zusammen. Sind beide erschöpft, beendet der Kernel Programme, und die Übersicht nennt die beendeten. " +
			"Belegter Swap heißt, dass dem Host schon Speicher fehlt, darum zählt der Anteil beides.",
		textResAboutLoad: "Die Last der letzten Minute geteilt durch die Zahl der CPU-Kerne. 1x heißt, jeder Kern ist ausgelastet, 1,5x heißt, Arbeit wartet auf einen Kern. " +
			"Eine Spitze von wenigen Minuten ist normal, darum gilt der Standard erst nach 15 Minuten.",
		textResAboutForecast: "Jede Stunde schätzt der Host-Dienst aus dem Stundenverlauf jedes Dateisystems nach dem Trend der letzten zwei Wochen, in wie vielen Tagen es voll ist. " +
			"Kurze Spitzen verschieben ihn nicht. Er warnt unter der hier eingestellten Zahl Tage, braucht zwei Tage Verlauf und ruht, solange der Verlauf der Auslastung aus ist (Einstellungen > Allgemein).",
		textTitleResources:   "Alarm: %s",
		textTitleResAsk:      "Alarme",
		textLeadResRule:      "Gespeichert mit sudo qhost host resource-alert-settings set. Der Host-Dienst folgt sofort. Die Warnung muss unter dem kritischen Wert liegen.",
		textLeadResForecast:  "Gespeichert mit sudo qhost host resource-alert-settings set. Der Host-Dienst folgt sofort.",
		textFieldResWarning:  "Warnung ab",
		textFieldResCritical: "Kritisch ab",
		textFieldResHold:     "Dauer",
		textFieldResForecast: "Vorhersage",
		textFieldResDays:     "Warnen unter (Tage)",
		textHintResPercent:   "Belegter Anteil in Prozent, über 0 und höchstens 100, zum Beispiel 85.",
		textHintResLoad:      "Ein Vielfaches der Zahl der Kerne, zum Beispiel 1.5.",
		textHintResHold:      "Wie lange der Wert über der Schwelle bleiben muss, 0s bis 24h, zum Beispiel 10m oder 1h30m.",
		textHintResForecast:  "an warnt, bevor eine Platte voll wird, aus lässt die Vorhersage weg.",
		textHintResDays:      "Warnt, wenn eine Platte voraussichtlich innerhalb dieser Tage voll wird, 1 bis 90.",
		textResBadValue:      "%s ist ungültig: %s",
		textResNothing:       "Nichts geändert.",
		textResSaved:         "Die Einstellungen der Alarme sind gespeichert.",
		textAskResources:     "Die Einstellungen der Alarme für %s ändern?",
		textWhatResources:    "Der Host-Dienst folgt sofort. Lagen, die jetzt gelten, beurteilt er ab der nächsten Messung nach den neuen Schwellen.",
		textOvResUsed:        "%s bei %s (Grenze %s), seit %s",
		textOvResForecast:    "Platte %s voll in %s Tagen (Grenze %s), seit %s",
		textOvResWarning:     "Warnung",
		textOvResCritical:    "kritisch",
	}
}
