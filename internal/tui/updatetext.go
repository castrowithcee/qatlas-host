package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the update rules form and of the list editor behind it.
const (
	textKeyUpdateRules kittui.TextID = "key.updaterules"
	textKeyApply       kittui.TextID = "key.apply"
	textKeyDone        kittui.TextID = "key.done"

	textTitleUpdate    kittui.TextID = "title.updaterules"
	textTitleTags      kittui.TextID = "title.tags"
	textTitleChangelog kittui.TextID = "title.changelog"
	textUpdateIntro    kittui.TextID = "updaterules.intro"

	textFieldUpdateMode      kittui.TextID = "field.updatemode"
	textHintUpdateMode       kittui.TextID = "hint.updatemode"
	textFieldCeiling         kittui.TextID = "field.ceiling"
	textHintCeiling          kittui.TextID = "hint.ceiling"
	textFieldMajor           kittui.TextID = "field.major"
	textHintMajor            kittui.TextID = "hint.major"
	textFieldObserve         kittui.TextID = "field.observe"
	textFieldRunLimit        kittui.TextID = "field.run_limit"
	textFieldPromoteSource   kittui.TextID = "field.promotesource"
	textHintPromoteSource    kittui.TextID = "hint.promotesource"
	textProblemPromoteSource kittui.TextID = "problem.promotesource"
	textHintObserve          kittui.TextID = "hint.observe"
	textHintRunLimit         kittui.TextID = "hint.run_limit"
	textFieldTrigger         kittui.TextID = "field.trigger"
	textHintTrigger          kittui.TextID = "hint.trigger"
	textFieldInterval        kittui.TextID = "field.interval"
	textHintInterval         kittui.TextID = "hint.interval"
	textTriggerWindow        kittui.TextID = "trigger.window"
	textTriggerInterval      kittui.TextID = "trigger.interval"
	textTriggerWebhook       kittui.TextID = "trigger.webhook"
	textCellInterval         kittui.TextID = "cell.interval"
	textCellWebhook          kittui.TextID = "cell.webhook"
	textModeAutomaticShort   kittui.TextID = "mode.automatic.short"
	textModeManualShort      kittui.TextID = "mode.manual.short"
	textProblemInterval      kittui.TextID = "problem.interval"
	textFieldTags            kittui.TextID = "field.tags"
	textHintTags             kittui.TextID = "hint.tags"
	textFieldChangelog       kittui.TextID = "field.changelog"
	textHintChangelog        kittui.TextID = "hint.changelog"

	textCeilingPatch  kittui.TextID = "ceiling.patch"
	textCeilingMinor  kittui.TextID = "ceiling.minor"
	textCeilingMajor  kittui.TextID = "ceiling.major"
	textMajorStepwise kittui.TextID = "major.stepwise"
	textMajorDirect   kittui.TextID = "major.direct"

	textColVariable    kittui.TextID = "col.variable"
	textColLine        kittui.TextID = "col.line"
	textTitleLine      kittui.TextID = "title.line"
	textFieldLine      kittui.TextID = "field.line"
	textHintLine       kittui.TextID = "hint.line"
	textHintLineValue  kittui.TextID = "hint.linevalue"
	textLineIntro      kittui.TextID = "line.intro"
	textLineEmpty      kittui.TextID = "line.empty"
	textProblemLine    kittui.TextID = "problem.line"
	textColPattern     kittui.TextID = "col.pattern"
	textColRepository  kittui.TextID = "col.repository"
	textHintVariable   kittui.TextID = "hint.variable"
	textHintPattern    kittui.TextID = "hint.pattern"
	textHintRepository kittui.TextID = "hint.repository"
	textTagsIntro      kittui.TextID = "tags.intro"
	textTagsEmpty      kittui.TextID = "tags.empty"
	textChangelogIntro kittui.TextID = "changelogedit.intro"
	textChangelogEmpty kittui.TextID = "changelogedit.empty"

	textProblemObserve   kittui.TextID = "problem.observe"
	textProblemRunLimit  kittui.TextID = "problem.run_limit"
	textProblemVarName   kittui.TextID = "problem.varname"
	textProblemRegex     kittui.TextID = "problem.regex"
	textProblemRepo      kittui.TextID = "problem.repo"
	textProblemListTwice kittui.TextID = "problem.listtwice"

	textAskUpdateRules    kittui.TextID = "ask.updaterules"
	textWhatUpdateLocal   kittui.TextID = "what.updaterules.local"
	textWhatUpdateRemote  kittui.TextID = "what.updaterules.remote"
	textWhatUpdateUnknown kittui.TextID = "what.updaterules.unknown"
	textDoneUpdate        kittui.TextID = "done.updaterules"
	textDoneUpdateSame    kittui.TextID = "done.updaterulessame"
)

func updateEnglish() map[kittui.TextID]string {
	return mergeTexts(map[kittui.TextID]string{
		textKeyUpdateRules: "update rules",
		textKeyApply:       "apply",
		textKeyDone:        "done",
		textTitleUpdate:    "Update rules of a stack",
		textTitleTags:      "Tag filters",
		textTitleChangelog: "Changelog repositories",
		textUpdateIntro:    "Rules of the stack %s. Backup, check and compose files stay as they are.",

		textFieldUpdateMode:      "Mode",
		textHintUpdateMode:       "automatic updates in the maintenance window, manual only on request",
		textFieldCeiling:         "Ceiling",
		textHintCeiling:          "the largest version step taken by itself. The value major always follows the newest version, also across majors (a single jump: Update to newest in the stack view)",
		textFieldMajor:           "Major jump",
		textHintMajor:            "stepwise goes one major version at a time, direct jumps to the newest",
		textFieldObserve:         "Observation (minutes)",
		textFieldRunLimit:        "Run time limit",
		textFieldPromoteSource:   "Promote source",
		textHintPromoteSource:    "stack whose versions 'promote' takes over by default. Empty for none, it restricts nothing",
		textProblemPromoteSource: "The source is the name of another stack, not this one.",
		textHintRunLimit:         "the longest a run may take, without the wait for readiness of the HTTP check (check.http). On timeout the run is rolled back with the reason timeout. Allowed are 5m to 6h, 30m by default",
		textHintObserve:          "after an update a failure within this time rolls it back. Cover migrations after major updates, as a healthcheck that is green during the migration misses their errors (see check.http). 0 is off, at most 1440",
		textFieldTrigger:         "Trigger",
		textHintTrigger:          "what makes Qatlas Host look for updates: the maintenance window, a regular poll or only a webhook",
		textFieldInterval:        "Interval (seconds)",
		textHintInterval:         "between two polls, 30 to 86400. Used with Polling only, ignored otherwise",
		textTriggerWindow:        "Maintenance window",
		textTriggerInterval:      "Polling",
		textTriggerWebhook:       "Webhook only",
		textCellInterval:         "%s, polling %ds",
		textCellWebhook:          "%s, webhook",
		textModeAutomaticShort:   "auto",
		textModeManualShort:      "man",
		textProblemInterval:      "The interval is a whole number of seconds from %d to %d.",
		textFieldTags:            "Tag filters",
		textHintTags:             "per version variable a regular expression the tags must match",
		textFieldChangelog:       "Changelog repositories",
		textHintChangelog:        "per version variable the GitHub repository of its releases",

		textCeilingPatch:  "patch",
		textCeilingMinor:  "minor",
		textCeilingMajor:  "major",
		textMajorStepwise: "stepwise",
		textMajorDirect:   "direct",

		textColLine:        "Line",
		textTitleLine:      "Release lines",
		textFieldLine:      "Release lines",
		textHintLine:       "per version variable how far one update step reaches: major or minor",
		textHintLineValue:  "major or minor",
		textLineIntro:      "minor makes the variable move to the newest version of the next release line, one line at a time. major, the default, takes the newest version the ceiling allows. The ceiling stays as it is.",
		textLineEmpty:      "No release lines, every variable is on major. {new} adds one.",
		textProblemLine:    "The release line is major or minor.",
		textColVariable:    "Variable",
		textColPattern:     "Pattern",
		textColRepository:  "Repository",
		textHintVariable:   "an image version variable of the stack",
		textHintPattern:    "a regular expression, e.g. ^[0-9.]+$",
		textHintRepository: "owner/name on GitHub",
		textTagsIntro:      "Only tags that match the pattern are offered as updates of the variable.",
		textTagsEmpty:      "No tag filters. {new} adds one.",
		textChangelogIntro: "The releases of this repository are shown as the changelog of the variable.",
		textChangelogEmpty: "No changelog repositories. {new} adds one.",

		textProblemObserve:   "The observation time is a whole number of minutes from 0 to %d.",
		textProblemRunLimit:  "The run time limit is a duration such as 30m or 2h, from 5m to 6h.",
		textProblemVarName:   "A variable name has letters, digits, _, . and -, and starts with a letter or _.",
		textProblemRegex:     "Not a valid regular expression: %s",
		textProblemRepo:      "Use a GitHub repository as owner/name.",
		textProblemListTwice: "%s is already in the list.",

		textAskUpdateRules:    "Save the update rules of the stack %s?",
		textWhatUpdateLocal:   "A commit with the new rules is created in the local stack folder. The rules act on the next update.",
		textWhatUpdateRemote:  "A commit with the new rules is created in the stack repository and pushed to its remote. The rules act on the next update.",
		textWhatUpdateUnknown: "A commit with the new rules is created in the stack repository. The rules act on the next update.",
		textDoneUpdate:        "Update rules of the stack %s saved.",
		textDoneUpdateSame:    "The update rules of the stack %s were already set, so nothing was committed.",
	}, mergeTexts(suggestEnglish(), majorEnglish()))
}

func updateGerman() map[kittui.TextID]string {
	return mergeTexts(map[kittui.TextID]string{
		textKeyUpdateRules: "Update-Regeln",
		textKeyApply:       "übernehmen",
		textKeyDone:        "fertig",
		textTitleUpdate:    "Update-Regeln eines Stacks",
		textTitleTags:      "Tag-Filter",
		textTitleChangelog: "Changelog-Repositories",
		textUpdateIntro:    "Regeln des Stacks %s. Backup, Prüfung und Compose-Dateien bleiben unverändert.",

		textFieldUpdateMode:      "Modus",
		textHintUpdateMode:       "automatisch aktualisiert im Wartungsfenster, manuell nur auf Anforderung",
		textFieldCeiling:         "Obergrenze",
		textHintCeiling:          "der größte Versionssprung, der von selbst erfolgt. Der Wert major folgt immer der neuesten Version, auch über Major-Grenzen (ein einzelner Sprung: Auf neueste aktualisieren in der Stack-Ansicht)",
		textFieldMajor:           "Major-Sprung",
		textHintMajor:            "stepwise geht eine Major-Version nach der anderen, direct springt zur neuesten",
		textFieldObserve:         "Beobachtung (Minuten)",
		textFieldRunLimit:        "Höchstdauer eines Laufs",
		textFieldPromoteSource:   "Übernahme-Quelle",
		textHintPromoteSource:    "Stack, dessen Versionen 'Übernehmen' standardmäßig nimmt. Leer für keine, sie schränkt nichts ein",
		textProblemPromoteSource: "Die Quelle ist der Name eines anderen Stacks, nicht dieses.",
		textHintRunLimit:         "die längste Dauer eines Laufs, ohne die Wartezeit auf Bereitschaft der HTTP-Prüfung (check.http). Bei Zeitüberschreitung wird der Lauf mit dem Grund timeout zurückgerollt. Erlaubt sind 5m bis 6h, standardmäßig 30m",
		textHintObserve:          "ein Ausfall in dieser Zeit nach einem Update setzt es zurück. Decke Migrationen nach Major-Updates ab, denn ein Healthcheck, der während der Migration schon grün ist, erkennt deren Fehler nicht (siehe check.http). 0 ist aus, höchstens 1440",
		textFieldTrigger:         "Auslöser",
		textHintTrigger:          "was Qatlas Host nach Updates suchen lässt: das Wartungsfenster, eine regelmäßige Abfrage oder nur ein Webhook",
		textFieldInterval:        "Abstand (Sekunden)",
		textHintInterval:         "zwischen zwei Abfragen, 30 bis 86400. Gilt nur bei Abfrage, sonst ignoriert",
		textTriggerWindow:        "Wartungsfenster",
		textTriggerInterval:      "Abfrage",
		textTriggerWebhook:       "Nur Webhook",
		textCellInterval:         "%s, Abfrage %ds",
		textCellWebhook:          "%s, Webhook",
		textModeAutomaticShort:   "auto",
		textModeManualShort:      "man",
		textProblemInterval:      "Der Abstand ist eine ganze Zahl von Sekunden von %d bis %d.",
		textFieldTags:            "Tag-Filter",
		textHintTags:             "je Versionsvariable ein regulärer Ausdruck, den die Tags erfüllen müssen",
		textFieldChangelog:       "Changelog-Repositories",
		textHintChangelog:        "je Versionsvariable das GitHub-Repository seiner Releases",

		textCeilingPatch:  "patch",
		textCeilingMinor:  "minor",
		textCeilingMajor:  "major",
		textMajorStepwise: "stepwise",
		textMajorDirect:   "direct",

		textColLine:        "Linie",
		textTitleLine:      "Release-Linien",
		textFieldLine:      "Release-Linien",
		textHintLine:       "je Versionsvariable, wie weit ein Update-Schritt reicht: major oder minor",
		textHintLineValue:  "major oder minor",
		textLineIntro:      "minor lässt die Variable zur neuesten Version der nächsten Release-Linie gehen, eine Linie nach der anderen. major, der Standard, nimmt die neueste Version, die die Obergrenze erlaubt. Die Obergrenze bleibt unverändert.",
		textLineEmpty:      "Keine Release-Linien, jede Variable steht auf major. {new} fügt eine hinzu.",
		textProblemLine:    "Die Release-Linie ist major oder minor.",
		textColVariable:    "Variable",
		textColPattern:     "Muster",
		textColRepository:  "Repository",
		textHintVariable:   "eine Image-Versionsvariable des Stacks",
		textHintPattern:    "ein regulärer Ausdruck, z. B. ^[0-9.]+$",
		textHintRepository: "owner/name auf GitHub",
		textTagsIntro:      "Nur Tags, die zum Muster passen, werden als Update der Variable angeboten.",
		textTagsEmpty:      "Keine Tag-Filter. {new} fügt einen hinzu.",
		textChangelogIntro: "Die Releases dieses Repositorys werden als Changelog der Variable gezeigt.",
		textChangelogEmpty: "Keine Changelog-Repositories. {new} fügt eines hinzu.",

		textProblemObserve:   "Die Beobachtungszeit ist eine ganze Zahl von Minuten von 0 bis %d.",
		textProblemRunLimit:  "Die Höchstdauer ist eine Dauer wie 30m oder 2h, von 5m bis 6h.",
		textProblemVarName:   "Ein Variablenname hat Buchstaben, Ziffern, _, . und - und beginnt mit einem Buchstaben oder _.",
		textProblemRegex:     "Kein gültiger regulärer Ausdruck: %s",
		textProblemRepo:      "Gib ein GitHub-Repository als owner/name an.",
		textProblemListTwice: "%s steht schon in der Liste.",

		textAskUpdateRules:    "Die Update-Regeln des Stacks %s speichern?",
		textWhatUpdateLocal:   "Im lokalen Stack-Ordner entsteht ein Commit mit den neuen Regeln. Die Regeln wirken beim nächsten Update.",
		textWhatUpdateRemote:  "Im Stack-Repository entsteht ein Commit mit den neuen Regeln und wird zum Remote gepusht. Die Regeln wirken beim nächsten Update.",
		textWhatUpdateUnknown: "Im Stack-Repository entsteht ein Commit mit den neuen Regeln. Die Regeln wirken beim nächsten Update.",
		textDoneUpdate:        "Update-Regeln des Stacks %s gespeichert.",
		textDoneUpdateSame:    "Die Update-Regeln des Stacks %s waren schon gesetzt. Es wurde nichts committet.",
	}, mergeTexts(suggestGerman(), majorGerman()))
}
