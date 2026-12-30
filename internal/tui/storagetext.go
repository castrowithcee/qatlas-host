package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of Settings > Storage.
const (
	textPageStorage       kittui.TextID = "page.storage"
	textLeadStorage       kittui.TextID = "lead.storage"
	textColStorageService kittui.TextID = "col.storage.service"
	textColOldest         kittui.TextID = "col.oldest"
	textColRetention      kittui.TextID = "col.retention"
	textStorageEmpty      kittui.TextID = "storage.empty"
	textStorageHost       kittui.TextID = "storage.host"
	textStorageDeploy     kittui.TextID = "storage.deploy"
	textStorageNone       kittui.TextID = "storage.none"
	textStorageEntries    kittui.TextID = "storage.entries"
	textStorageRule       kittui.TextID = "storage.rule"
	textStorageEntry      kittui.TextID = "storage.entry"
	textTitleStorageEntry kittui.TextID = "title.storageentry"
	textStorageUnread     kittui.TextID = "storage.unread"
	textStorageWho        kittui.TextID = "storage.who"
	textStorageFreed      kittui.TextID = "storage.freed"
	textStorageNote       kittui.TextID = "storage.note"
	textStorageNoSpace    kittui.TextID = "storage.nospace"
	textKeyStorageClean   kittui.TextID = "key.storageclean"
	textTitleStorageClean kittui.TextID = "title.storageclean"
	textAskStorageClean   kittui.TextID = "ask.storageclean"
	textWhatStorageClean  kittui.TextID = "what.storageclean"
	textDoneStorageClean  kittui.TextID = "done.storageclean"
)

func storageEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageStorage:       "Storage",
		textLeadStorage:       "What the services store, how large it is and how long they keep it, and the cleanup of old data",
		textColStorageService: "Service",
		textColOldest:         "Oldest entry",
		textColRetention:      "Retention",
		textStorageEmpty:      "No store could be read.",
		textStorageHost:       "Host",
		textStorageDeploy:     "Deploy %s",
		textStorageNone:       "none",
		textStorageEntries:    "%d entries",
		textStorageRule:       "own rule",
		textStorageEntry:      "What this store holds and how long it keeps it.",
		textTitleStorageEntry: "Stored data",
		textStorageUnread:     "%s could not be read: %s. Its stores are not shown.",
		textStorageWho:        "%s, %s",
		textStorageFreed:      "%s: freed %s",
		textStorageNote:       "%s: freed %s, %s",
		textStorageNoSpace:    "%s: freed %s, the file was not compacted because there is too little free space (%s)",
		textKeyStorageClean:   "Clean up",
		textTitleStorageClean: "Clean up stored data",
		textAskStorageClean:   "Delete everything that is older than its retention in every store, and give the space back?",
		textWhatStorageClean:  "Only expired data goes, and it is gone for good. A store with no retention keeps all it has. Backups of a stack keep following the rules of their stack.",
		textDoneStorageClean:  "Cleaned up. %s given back.",
	}
}

func storageGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageStorage:       "Speicher",
		textLeadStorage:       "Was die Dienste speichern, wie groß es ist und wie lange sie es behalten, und das Aufräumen alter Daten",
		textColStorageService: "Dienst",
		textColOldest:         "Ältester Eintrag",
		textColRetention:      "Aufbewahrung",
		textStorageEmpty:      "Kein Speicher konnte gelesen werden.",
		textStorageHost:       "Host",
		textStorageDeploy:     "Deploy %s",
		textStorageNone:       "keine",
		textStorageEntries:    "%d Einträge",
		textStorageRule:       "eigene Regel",
		textStorageEntry:      "Was dieser Speicher enthält und wie lange er es aufbewahrt.",
		textTitleStorageEntry: "Gespeicherte Daten",
		textStorageUnread:     "%s konnte nicht gelesen werden: %s. Seine Speicher werden nicht gezeigt.",
		textStorageWho:        "%s, %s",
		textStorageFreed:      "%s: %s freigegeben",
		textStorageNote:       "%s: %s freigegeben, %s",
		textStorageNoSpace:    "%s: %s freigegeben, die Datei wurde nicht verdichtet, weil zu wenig Platz frei ist (%s)",
		textKeyStorageClean:   "Aufräumen",
		textTitleStorageClean: "Gespeicherte Daten aufräumen",
		textAskStorageClean:   "Alles löschen, was in einem Speicher älter ist als seine Aufbewahrung, und den Platz zurückgeben?",
		textWhatStorageClean:  "Nur Abgelaufenes wird gelöscht, und es ist endgültig weg. Ein Speicher ohne Aufbewahrung behält alles. Backups eines Stacks folgen weiter den Regeln ihres Stacks.",
		textDoneStorageClean:  "Aufgeräumt. %s zurückgegeben.",
	}
}
