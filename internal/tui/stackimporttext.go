package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of importing a stack from the archive of an export.
const (
	textKeyStackImport          kittui.TextID = "key.stackimport"
	textTitleStackImport        kittui.TextID = "title.stackimport"
	textTitleImportPlan         kittui.TextID = "title.stackimportplan"
	textLeadStackImport         kittui.TextID = "stackimport.lead"
	textLeadImportLoading       kittui.TextID = "stackimport.leadloading"
	textFieldImportFile         kittui.TextID = "stackimport.fieldfile"
	textHintImportFile          kittui.TextID = "stackimport.hintfile"
	textFieldImportPass         kittui.TextID = "stackimport.fieldpass"
	textHintImportPass          kittui.TextID = "stackimport.hintpass"
	textFieldImportFolder       kittui.TextID = "stackimport.fieldfolder"
	textHintImportFolder        kittui.TextID = "stackimport.hintfolder"
	textProblemImportAbs        kittui.TextID = "stackimport.problemabs"
	textImportNoBackend         kittui.TextID = "stackimport.nobackend"
	textImportUnreadable        kittui.TextID = "stackimport.unreadable"
	textAskImportPlan           kittui.TextID = "stackimport.askplan"
	textAskImportBlocked        kittui.TextID = "stackimport.askblocked"
	textWhatImportPlan          kittui.TextID = "stackimport.whatplan"
	textWhatImportBlocked       kittui.TextID = "stackimport.whatblocked"
	textAskImport               kittui.TextID = "stackimport.ask"
	textAskImportDeploy         kittui.TextID = "stackimport.askdeploy"
	textWhatImport              kittui.TextID = "stackimport.what"
	textImportInto              kittui.TextID = "stackimport.into"
	textImportArchive           kittui.TextID = "stackimport.archive"
	textImportStill             kittui.TextID = "stackimport.still"
	textImportRunning           kittui.TextID = "stackimport.running"
	textImportSHA               kittui.TextID = "stackimport.sha"
	textImportNoService         kittui.TextID = "stackimport.noservice"
	textHeadImportBlocks        kittui.TextID = "stackimport.head.blocks"
	textImportDetail            kittui.TextID = "stackimport.detail"
	textImportBlockUnchecked    kittui.TextID = "stackimport.blockunchecked"
	textHeadImportRights        kittui.TextID = "stackimport.head.rights"
	textImportRightsNote        kittui.TextID = "stackimport.rightsnote"
	textImportNoRights          kittui.TextID = "stackimport.norights"
	textImportFullRight         kittui.TextID = "stackimport.fullright"
	textImportMount             kittui.TextID = "stackimport.mount"
	textImportMountRO           kittui.TextID = "stackimport.mountro"
	textImportMountSocket       kittui.TextID = "stackimport.mountsocket"
	textImportMountTarget       kittui.TextID = "stackimport.mounttarget"
	textImportCommand           kittui.TextID = "stackimport.command"
	textImportRight             kittui.TextID = "stackimport.right"
	textImportOutside           kittui.TextID = "stackimport.outside"
	textImportBuild             kittui.TextID = "stackimport.build"
	textHeadImportImages        kittui.TextID = "stackimport.head.images"
	textImportImage             kittui.TextID = "stackimport.image"
	textImportImageLocal        kittui.TextID = "stackimport.image.local"
	textImportImageAvailable    kittui.TextID = "stackimport.image.available"
	textImportImageOther        kittui.TextID = "stackimport.image.other"
	textImportImageUnknown      kittui.TextID = "stackimport.image.unknown"
	textHeadImportData          kittui.TextID = "stackimport.head.data"
	textImportBytes             kittui.TextID = "stackimport.bytes"
	textImportFolderData        kittui.TextID = "stackimport.folder"
	textImportVolume            kittui.TextID = "stackimport.volume"
	textImportVolumeEmpty       kittui.TextID = "stackimport.volumeempty"
	textImportOmitted           kittui.TextID = "stackimport.omitted"
	textHeadImportDumps         kittui.TextID = "stackimport.head.dumps"
	textImportDumpLoad          kittui.TextID = "stackimport.dumpload"
	textImportDumpSkip          kittui.TextID = "stackimport.dumpskip"
	textHeadImportNotes         kittui.TextID = "stackimport.head.notes"
	textImportOldUnchecked      kittui.TextID = "stackimport.oldunchecked"
	textHeadImportUnchecked     kittui.TextID = "stackimport.head.unchecked"
	textImportUnchecked         kittui.TextID = "stackimport.unchecked"
	textHeadImportRoutes        kittui.TextID = "stackimport.head.routes"
	textImportPort              kittui.TextID = "stackimport.port"
	textImportPortOpen          kittui.TextID = "stackimport.portopen"
	textImportPortReason        kittui.TextID = "stackimport.portreason"
	textFieldImportInto         kittui.TextID = "stackimport.fieldinto"
	textHintImportInto          kittui.TextID = "stackimport.hintinto"
	textImportOwn               kittui.TextID = "stackimport.own"
	textImportIntoLocal         kittui.TextID = "stackimport.intolocal"
	textImportIntoRemote        kittui.TextID = "stackimport.intoremote"
	textProblemImportFolderInto kittui.TextID = "stackimport.problemfolderinto"
	textImportIntoNoService     kittui.TextID = "stackimport.intonoservice"
	textAskImportInto           kittui.TextID = "stackimport.askinto"
	textImportSourceOwn         kittui.TextID = "stackimport.source.own"
	textImportSourceJoins       kittui.TextID = "stackimport.source.joins"
	textImportSourcePush        kittui.TextID = "stackimport.source.push"
	textImportSourceNoPush      kittui.TextID = "stackimport.source.nopush"
	textHeadImportSource        kittui.TextID = "stackimport.head.source"
)

var stackImportTexts = map[kittui.TextID][2]string{
	textKeyStackImport:   {"import", "Import"},
	textTitleStackImport: {"Import a stack", "Einen Stack importieren"},
	textTitleImportPlan:  {"Preview of the import", "Vorschau des Imports"},
	textLeadStackImport: {
		"A stack is set up here from the archive that 'export' wrote on another host. qhost reads the whole archive first and shows you what the import would do. Nothing is changed before you confirm.",
		"Hier wird ein Stack aus dem Archiv eingerichtet, das 'Export' auf einem anderen Host geschrieben hat. qhost liest zuerst das ganze Archiv und zeigt dir, was der Import tun würde. Vor deiner Bestätigung ändert sich nichts.",
	},
	textLeadImportLoading: {
		"Reading and checking the archive. This can take a while for a large archive ...",
		"Das Archiv wird gelesen und geprüft. Bei einem großen Archiv kann das dauern ...",
	},
	textFieldImportFile: {"File", "Datei"},
	textHintImportFile: {
		"Absolute path of the archive, a file that ends in .tar.age.",
		"Absoluter Pfad des Archivs, einer Datei, die auf .tar.age endet.",
	},
	textFieldImportPass: {"Passphrase", "Passphrase"},
	textHintImportPass: {
		"The passphrase that the export showed. It is not shown here and kept nowhere.",
		"Die Passphrase, die der Export gezeigt hat. Sie wird hier nicht angezeigt und nirgends gespeichert.",
	},
	textFieldImportFolder: {"Folder", "Ordner"},
	textHintImportFolder: {
		"Optional. The new folder of the stack, which the import makes. Empty: /srv/ and the name of the stack.",
		"Optional. Der neue Ordner des Stacks, den der Import anlegt. Leer: /srv/ und der Name des Stacks.",
	},
	textProblemImportAbs: {
		"Give the absolute path of the file, starting with a slash.",
		"Gib den absoluten Pfad der Datei an, beginnend mit einem Schrägstrich.",
	},
	textImportNoBackend: {
		"The import is not available in this session.",
		"Der Import ist in dieser Sitzung nicht verfügbar.",
	},
	textImportUnreadable: {
		"The archive cannot be imported: %s. Nothing was changed.",
		"Das Archiv lässt sich nicht importieren: %s. Nichts wurde geändert.",
	},
	textAskImportBlocked: {
		"The stack %s cannot be imported yet.",
		"Der Stack %s lässt sich noch nicht importieren.",
	},
	textWhatImportBlocked: {
		"Nothing was changed. Resolve what stands against the import, then start it again.",
		"Nichts wurde geändert. Räume aus dem Weg, was gegen den Import steht, und starte ihn dann erneut.",
	},
	textAskImportPlan: {
		"Does the stack %s go on, into the folder %s, once you have read what it may do on this host?",
		"Soll es mit dem Stack %s weitergehen, im Ordner %s, nachdem du gelesen hast, was er auf diesem Host darf?",
	},
	textWhatImportPlan: {
		"Nothing was changed so far. Anyone can make an archive, and its stack runs with the rights its files ask for. Read every line, above all the warnings. Scroll with the arrow keys.",
		"Bisher wurde nichts geändert. Jeder kann ein Archiv erzeugen, und sein Stack läuft mit den Rechten, die seine Dateien verlangen. Lies jede Zeile, vor allem die Warnungen. Blättere mit den Pfeiltasten.",
	},
	textAskImport: {
		"Import the stack %s into the new folder %s, and let it do on this host what the preview lists?",
		"Den Stack %s in den neuen Ordner %s importieren und ihn auf diesem Host tun lassen, was die Vorschau aufführt?",
	},
	textAskImportDeploy: {
		"The deploy service is not set up yet: it is set up first, and the area Deployment is turned on. Both stay if the import is taken back.",
		"Der Deploy-Dienst ist noch nicht eingerichtet: Er wird zuerst eingerichtet, und der Bereich Deployment wird eingeschaltet. Beides bleibt, wenn der Import zurückgenommen wird.",
	},
	textWhatImport: {
		"The import makes the folder, copies the files, secrets, data and volumes of the stack, loads its dumps, pulls its images and starts it. If a step fails, it takes back everything it made. The archive and the old host never change.",
		"Der Import legt den Ordner an, kopiert Dateien, Geheimnisse, Daten und Volumes des Stacks, lädt seine Dumps, holt seine Images und startet ihn. Scheitert ein Schritt, nimmt er alles zurück, was er angelegt hat. Das Archiv und der alte Host bleiben unverändert.",
	},
	textImportInto: {"Stack %s, folder %s", "Stack %s, Ordner %s"},
	textImportArchive: {
		"Archive %s, %s, written %s by qhost %s on %s.",
		"Archiv %s, %s, geschrieben am %s von qhost %s auf %s.",
	},
	textImportStill: {
		"The stack stood still while it was exported.",
		"Der Stack stand beim Export still.",
	},
	textImportRunning: {
		"The stack kept running while it was exported, so its files need not fit together.",
		"Der Stack lief beim Export weiter, darum passen seine Dateien nicht unbedingt zusammen.",
	},
	textImportSHA: {"SHA-256 of the file: %s", "SHA-256 der Datei: %s"},
	textImportNoService: {
		"The deploy service does not answer: conflicts with stacks, volumes and images of this host are checked only once it is set up. The import sets it up first.",
		"Der Deploy-Dienst antwortet nicht: Konflikte mit Stacks, Volumes und Images dieses Hosts werden erst geprüft, wenn er eingerichtet ist. Der Import richtet ihn zuerst ein.",
	},
	textHeadImportBlocks: {"What stands against the import (%d)", "Was gegen den Import steht (%d)"},
	textImportDetail:     {"Detail: %s", "Einzelheit: %s"},
	textImportBlockUnchecked: {
		"Not checked, and it may block the import: %s, %s",
		"Nicht geprüft, und es kann den Import sperren: %s, %s",
	},
	textHeadImportRights: {
		"WARNING: What the stack may do on this host",
		"WARNUNG: Was der Stack auf diesem Host darf",
	},
	textImportRightsNote: {
		"Anyone can make an archive. Read every line before you confirm.",
		"Jeder kann ein Archiv erzeugen. Lies jede Zeile, bevor du bestätigst.",
	},
	textImportNoRights: {
		"Nothing beyond a plain container was found.",
		"Es wurde nichts gefunden, was über einen einfachen Container hinausgeht.",
	},
	textImportFullRight: {
		"!! %s: %s %s (full control over this host)",
		"!! %s: %s %s (volle Kontrolle über diesen Host)",
	},
	textImportMount: {"! %s mounts the folder %s of this host", "! %s bindet den Ordner %s dieses Hosts ein"},
	textImportMountRO: {
		"! %s mounts the folder %s of this host (read-only)",
		"! %s bindet den Ordner %s dieses Hosts ein (nur lesend)",
	},
	textImportMountSocket: {
		"!! %s mounts %s, which reaches the socket of the container engine (full control over this host)",
		"!! %s bindet %s ein, das den Socket der Container-Engine erreicht (volle Kontrolle über diesen Host)",
	},
	textImportMountTarget: {"it leads to %s", "es führt zu %s"},
	textImportCommand: {
		"! The setting %s runs this command: %s",
		"! Die Einstellung %s führt diesen Befehl aus: %s",
	},
	textImportRight: {"! %s: %s %s", "! %s: %s %s"},
	textImportOutside: {
		"! It reads a file or folder of this host: %s",
		"! Er liest eine Datei oder einen Ordner dieses Hosts: %s",
	},
	textImportBuild: {
		"! %s: its image is built on this host from the files of the stack",
		"! %s: Sein Image wird auf diesem Host aus den Dateien des Stacks gebaut",
	},
	textHeadImportImages:     {"Images (%d)", "Images (%d)"},
	textImportImage:          {"%s: %s", "%s: %s"},
	textImportImageLocal:     {"here already", "schon hier"},
	textImportImageAvailable: {"in its registry for this architecture", "in seiner Registry für diese Architektur"},
	textImportImageOther:     {"NOT for this architecture", "NICHT für diese Architektur"},
	textImportImageUnknown:   {"not checked", "nicht geprüft"},
	textHeadImportData:       {"Data", "Daten"},
	textImportBytes:          {"%s in all", "%s insgesamt"},
	textImportFolderData:     {"Folder %s", "Ordner %s"},
	textImportVolume:         {"Volume %s", "Volume %s"},
	textImportVolumeEmpty:    {"Volume %s, which had no data yet", "Volume %s, das noch keine Daten hatte"},
	textImportOmitted: {
		"Left out by the export (sockets, pipes, devices): %s",
		"Vom Export ausgelassen (Sockets, Pipes, Geräte): %s",
	},
	textHeadImportDumps: {"Dumps (%d)", "Dumps (%d)"},
	textImportDumpLoad:  {"%s: loaded into the database", "%s: wird in die Datenbank geladen"},
	textImportDumpSkip:  {"%s: not loaded, %s", "%s: wird nicht geladen, %s"},
	textHeadImportNotes: {"Notes of the export (%d)", "Hinweise des Exports (%d)"},
	textImportOldUnchecked: {
		"Not checked on the old host: %s, %s",
		"Auf dem alten Host nicht geprüft: %s, %s",
	},
	textHeadImportUnchecked: {
		"Not checked, so the stack may do more than shown (%d)",
		"Nicht geprüft, darum darf der Stack mehr als gezeigt (%d)",
	},
	textImportUnchecked: {"%s: %s", "%s: %s"},
	textHeadImportRoutes: {
		"Routes and ports of the old host, not set up by the import (%d)",
		"Routen und Ports des alten Hosts, vom Import nicht eingerichtet (%d)",
	},
	textImportPort:      {"Port %d of %s", "Port %d von %s"},
	textImportPortOpen:  {"Port %d of %s, was open in the firewall", "Port %d von %s, war in der Firewall offen"},
	textFieldImportInto: {"Into", "Wohin"},
	textHintImportInto: {
		"A new stack folder of its own, or a source that exists, where the stack becomes a folder in one commit.",
		"In einen neuen Stack-Ordner für sich oder in eine bestehende Quelle, in der der Stack in einem Commit zum Ordner wird.",
	},
	textImportOwn:        {"a new stack folder of its own", "ein neuer Stack-Ordner für sich"},
	textImportIntoLocal:  {"into the source %s", "in die Quelle %s"},
	textImportIntoRemote: {"into the source %s, with a remote", "in die Quelle %s, mit Remote"},
	textProblemImportFolderInto: {
		"A source is chosen, and the stack gets the folder named like it in the source. Leave this field empty.",
		"Eine Quelle ist gewählt, und der Stack bekommt in ihr den Ordner mit seinem Namen. Lass dieses Feld leer.",
	},
	textImportIntoNoService: {
		"The deploy service does not answer, so the source cannot be checked. An import into a source needs it: start the deploy service first, then read the preview again.",
		"Der Deploy-Dienst antwortet nicht, darum lässt sich die Quelle nicht prüfen. Ein Import in eine Quelle braucht ihn: Starte zuerst den Deploy-Dienst und lies die Vorschau dann erneut.",
	},
	textAskImportInto: {
		"Import the stack %s as the folder %[2]s of the source %[3]s, and let it do on this host what the preview lists?",
		"Den Stack %s als Ordner %[2]s der Quelle %[3]s importieren und ihn auf diesem Host tun lassen, was die Vorschau aufführt?",
	},
	textImportSourceOwn: {
		"The folder becomes a local source of its own without a remote.",
		"Der Ordner wird eine lokale Quelle für sich ohne Remote.",
	},
	textImportSourceJoins: {
		"The folder joins the source %s in one commit.",
		"Der Ordner kommt in einem Commit in die Quelle %s.",
	},
	textImportSourcePush: {
		"The folder joins the source %s in one commit, which is pushed to %s.",
		"Der Ordner kommt in einem Commit in die Quelle %s, der nach %s gepusht wird.",
	},
	textImportSourceNoPush: {
		"The folder joins the source %s in one commit. The source has no remote, so nothing is pushed.",
		"Der Ordner kommt in einem Commit in die Quelle %s. Die Quelle hat kein Remote, darum wird nichts gepusht.",
	},
	textHeadImportSource: {"What to know of the source (%d)", "Was zur Quelle zu wissen ist (%d)"},
	textImportPortReason: {"Port %d of %s, was open in the firewall: %s", "Port %d von %s, war in der Firewall offen: %s"},
}

func stackImportEnglish() map[kittui.TextID]string {
	return joinTexts(pickTexts(stackImportTexts, 0), importIssueWords(0))
}

func stackImportGerman() map[kittui.TextID]string {
	return joinTexts(pickTexts(stackImportTexts, 1), importIssueWords(1))
}
