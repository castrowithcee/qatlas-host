package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the area Monitoring and its page Logs.
const (
	textAreaMonitoring   kittui.TextID = "area.monitoring"
	textPageLogs         kittui.TextID = "page.logs"
	textColErrors        kittui.TextID = "col.errors"
	textColWarnings      kittui.TextID = "col.warnings"
	textColLast          kittui.TextID = "col.last"
	textColMeaning       kittui.TextID = "col.meaning"
	textColLevel         kittui.TextID = "col.level"
	textColMessage       kittui.TextID = "col.message"
	textLogsNoGroups     kittui.TextID = "logs.nogroups"
	textLogsNoEntries    kittui.TextID = "logs.noentries"
	textLogsLvlError     kittui.TextID = "logs.lvl.error"
	textLogsLvlWarning   kittui.TextID = "logs.lvl.warning"
	textLogsLvlNotice    kittui.TextID = "logs.lvl.notice"
	textLogsLvlInfo      kittui.TextID = "logs.lvl.info"
	textLogsLvlDebug     kittui.TextID = "logs.lvl.debug"
	textLogsHint         kittui.TextID = "logs.hint"
	textLogsHintRoot     kittui.TextID = "logs.hintroot"
	textLogsReading      kittui.TextID = "logs.reading"
	textLogsSumHead      kittui.TextID = "logs.sumhead"
	textLogsFullHead     kittui.TextID = "logs.fullhead"
	textLogsReadWith     kittui.TextID = "logs.readwith"
	textLogsTruncated    kittui.TextID = "logs.truncated"
	textLogsAll          kittui.TextID = "logs.all"
	textLogsSinceDefault kittui.TextID = "logs.sincedefault"
	textLogsNow          kittui.TextID = "logs.now"
	textLogsFilterLine   kittui.TextID = "logs.filterline"
	textLogsFirstLast    kittui.TextID = "logs.firstlast"
	textLogsExample      kittui.TextID = "logs.example"
	textLogsNoPattern    kittui.TextID = "logs.nopattern"
	textLogsLevelError   kittui.TextID = "logs.level.error"
	textLogsLevelWarning kittui.TextID = "logs.level.warning"
	textLogsLevelNotice  kittui.TextID = "logs.level.notice"
	textLogsLevelInfo    kittui.TextID = "logs.level.info"
	textLogsBadTime      kittui.TextID = "logs.badtime"
	textKeyLogsEntries   kittui.TextID = "key.logsentries"
	textKeyLogsSummary   kittui.TextID = "key.logssummary"
	textKeyLogsFilter    kittui.TextID = "key.logsfilter"
	textTitleLogsFilter  kittui.TextID = "title.logsfilter"
	textLeadLogsFilter   kittui.TextID = "lead.logsfilter"
	textFieldLogsService kittui.TextID = "field.logsservice"
	textFieldLogsLevel   kittui.TextID = "field.logslevel"
	textFieldLogsSince   kittui.TextID = "field.logssince"
	textFieldLogsUntil   kittui.TextID = "field.logsuntil"
	textFieldLogsText    kittui.TextID = "field.logstext"
	textHintLogsService  kittui.TextID = "hint.logsservice"
	textHintLogsLevel    kittui.TextID = "hint.logslevel"
	textHintLogsSince    kittui.TextID = "hint.logssince"
	textHintLogsUntil    kittui.TextID = "hint.logsuntil"
	textHintLogsText     kittui.TextID = "hint.logstext"
)

func logsEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAreaMonitoring: "Monitoring",
		textPageLogs:       "Logs",
		textColErrors:      "Errors",
		textColWarnings:    "Warnings",
		textColLast:        "Last",
		textColMeaning:     "Meaning",
		textColLevel:       "Level",
		textColMessage:     "Message",
		textLogsNoGroups:   "No errors or warnings in this period.",
		textLogsNoEntries:  "No entries match the filter.",
		textLogsLvlError:   "error",
		textLogsLvlWarning: "warning",
		textLogsLvlNotice:  "notice",
		textLogsLvlInfo:    "info",
		textLogsLvlDebug:   "debug",
		textLogsHint: "The system log (the journal) holds the messages of this host and its services. Only root may read all of it, " +
			"so this page reads nothing on its own: {reload} reads it with sudo qhost logs, and sudo asks for your password. " +
			"sudo forgets the password after %d min without input (Settings > General). Then this page empties itself, and {reload} reads again.",
		textLogsHintRoot:     "The system log (the journal) holds the messages of this host and its services. The interface runs as root and reads it with qhost logs. {reload} reads it again.",
		textLogsReading:      "Reading the system log...",
		textLogsSumHead:      "Errors: %d, warnings: %d, from %s to %s, grouped by service. {enter} shows all entries of the marked service.",
		textLogsFullHead:     "Page %d of %d, %d entries match. %s",
		textLogsReadWith:     "Read with: %s",
		textLogsTruncated:    "More entries exist than were read, so counts and pages are a lower bound. A shorter period in the filter ({filter}) shows all of them.",
		textLogsAll:          "all",
		textLogsSinceDefault: "24h",
		textLogsNow:          "now",
		textLogsFilterLine:   "Service: %s, severity: %s, since: %s, until: %s, text: %s.",
		textLogsFirstLast:    "First at %s, last at %s.",
		textLogsExample:      "Example (%s): %s",
		textLogsNoPattern:    "Qatlas Host knows no explanation for these messages. {enter} shows all entries of the service.",
		textLogsLevelError:   "errors",
		textLogsLevelWarning: "warnings and errors",
		textLogsLevelNotice:  "notices, warnings and errors",
		textLogsLevelInfo:    "everything but debug",
		textLogsBadTime:      "%q is neither a duration such as 15m or 2h nor a time such as 2026-01-02T15:04:05Z",
		textKeyLogsEntries:   "entries",
		textKeyLogsSummary:   "summary",
		textKeyLogsFilter:    "filter",
		textTitleLogsFilter:  "Filter the system log",
		textLeadLogsFilter:   "The entries are read with sudo qhost logs --full and these values. An empty field limits nothing.",
		textFieldLogsService: "Service",
		textFieldLogsLevel:   "Severity",
		textFieldLogsSince:   "Since",
		textFieldLogsUntil:   "Until",
		textFieldLogsText:    "Text",
		textHintLogsService:  "the systemd unit, such as ssh.service or ssh. Empty for all services",
		textHintLogsLevel:    "which entries show, by how severe they are",
		textHintLogsSince:    "a duration back from now, such as 30m or 2h, or a time such as 2026-01-02T15:04:05Z. Empty for 24h",
		textHintLogsUntil:    "the end in the same form. Empty for now",
		textHintLogsText:     "a part of the message or of the service, upper and lower case alike",
	}
}

func logsGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAreaMonitoring: "Überwachung",
		textPageLogs:       "Logs",
		textColErrors:      "Fehler",
		textColWarnings:    "Warnungen",
		textColLast:        "Zuletzt",
		textColMeaning:     "Bedeutung",
		textColLevel:       "Stufe",
		textColMessage:     "Meldung",
		textLogsNoGroups:   "Keine Fehler und Warnungen in diesem Zeitraum.",
		textLogsNoEntries:  "Keine Einträge passen zum Filter.",
		textLogsLvlError:   "Fehler",
		textLogsLvlWarning: "Warnung",
		textLogsLvlNotice:  "Hinweis",
		textLogsLvlInfo:    "Info",
		textLogsLvlDebug:   "Debug",
		textLogsHint: "Das Systemprotokoll (das Journal) hält die Meldungen dieses Hosts und seiner Dienste. Alles darin darf nur root lesen, " +
			"darum liest diese Seite nichts von selbst: {reload} liest es mit sudo qhost logs, und sudo fragt nach deinem Passwort. " +
			"sudo vergisst das Passwort nach %d min ohne Eingabe (Einstellungen > Allgemein), dann leert sich diese Seite, und {reload} liest neu.",
		textLogsHintRoot:     "Das Systemprotokoll (das Journal) hält die Meldungen dieses Hosts und seiner Dienste. Die Oberfläche läuft als root und liest es mit qhost logs, {reload} liest es neu.",
		textLogsReading:      "Das Systemprotokoll wird gelesen...",
		textLogsSumHead:      "Fehler: %d, Warnungen: %d, von %s bis %s, nach Dienst gruppiert. {enter} zeigt alle Einträge des markierten Dienstes.",
		textLogsFullHead:     "Seite %d von %d, %d Einträge passen. %s",
		textLogsReadWith:     "Gelesen mit: %s",
		textLogsTruncated:    "Es gibt mehr Einträge, als gelesen wurden, darum sind Zahlen und Seiten eine Untergrenze. Ein kürzerer Zeitraum im Filter ({filter}) zeigt alle.",
		textLogsAll:          "alle",
		textLogsSinceDefault: "24h",
		textLogsNow:          "jetzt",
		textLogsFilterLine:   "Dienst: %s, Schwere: %s, seit: %s, bis: %s, Text: %s.",
		textLogsFirstLast:    "Zuerst um %s, zuletzt um %s.",
		textLogsExample:      "Beispiel (%s): %s",
		textLogsNoPattern:    "Qatlas Host kennt keine Erklärung für diese Meldungen. {enter} zeigt alle Einträge des Dienstes.",
		textLogsLevelError:   "Fehler",
		textLogsLevelWarning: "Warnungen und Fehler",
		textLogsLevelNotice:  "Hinweise, Warnungen und Fehler",
		textLogsLevelInfo:    "alles außer Debug",
		textLogsBadTime:      "%q ist weder eine Dauer wie 15m oder 2h noch eine Zeit wie 2026-01-02T15:04:05Z",
		textKeyLogsEntries:   "Einträge",
		textKeyLogsSummary:   "Zusammenfassung",
		textKeyLogsFilter:    "Filter",
		textTitleLogsFilter:  "Systemprotokoll filtern",
		textLeadLogsFilter:   "Die Einträge werden mit sudo qhost logs --full und diesen Werten gelesen. Ein leeres Feld schränkt nichts ein.",
		textFieldLogsService: "Dienst",
		textFieldLogsLevel:   "Schwere",
		textFieldLogsSince:   "Seit",
		textFieldLogsUntil:   "Bis",
		textFieldLogsText:    "Text",
		textHintLogsService:  "die systemd-Unit, etwa ssh.service oder ssh. Leer für alle Dienste",
		textHintLogsLevel:    "welche Einträge erscheinen, nach ihrer Schwere",
		textHintLogsSince:    "eine Dauer zurück ab jetzt, etwa 30m oder 2h, oder eine Zeit wie 2026-01-02T15:04:05Z. Leer für 24h",
		textHintLogsUntil:    "das Ende in derselben Form. Leer für jetzt",
		textHintLogsText:     "ein Teil der Meldung oder des Dienstes, Groß- und Kleinschreibung gleich",
	}
}
