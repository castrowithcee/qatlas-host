package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the ACL on System > Folders. Names of users and groups come in as arguments.
const (
	textKeyACL kittui.TextID = "key.acl"

	textFolderACLHead        kittui.TextID = "folders.aclhead"
	textFolderACLDefaultHead kittui.TextID = "folders.acldefaulthead"
	textFolderACLNone        kittui.TextID = "folders.aclnone"
	textFolderACLMask        kittui.TextID = "folders.aclmask"
	textACLEntryUser         kittui.TextID = "acl.entryuser"
	textACLEntryGroup        kittui.TextID = "acl.entrygroup"
	textACLLimitedUser       kittui.TextID = "acl.limiteduser"
	textACLLimitedGroup      kittui.TextID = "acl.limitedgroup"
	textACLRead              kittui.TextID = "acl.read"
	textACLWrite             kittui.TextID = "acl.write"
	textACLExecute           kittui.TextID = "acl.execute"
	textACLNoEntry           kittui.TextID = "acl.noentry"
	textACLWhoUser           kittui.TextID = "acl.whouser"
	textACLWhoGroup          kittui.TextID = "acl.whogroup"
	textACLScopeAccess       kittui.TextID = "acl.scopeaccess"
	textACLScopeDefault      kittui.TextID = "acl.scopedefault"
	textACLRemove            kittui.TextID = "acl.remove"

	textTitleChangeACL kittui.TextID = "title.changeacl"
	textLeadACL        kittui.TextID = "lead.acl"
	textFieldACLScope  kittui.TextID = "field.aclscope"
	textFieldACLWho    kittui.TextID = "field.aclwho"
	textFieldACLMay    kittui.TextID = "field.aclmay"
	textHintACLScope   kittui.TextID = "hint.aclscope"
	textHintACLWho     kittui.TextID = "hint.aclwho"
	textHintACLMay     kittui.TextID = "hint.aclmay"
	textAskACL         kittui.TextID = "ask.acl"
	textACLMaskNote    kittui.TextID = "acl.masknote"
	textACLNoNames     kittui.TextID = "acl.nonames"
	textACLNoSuchEntry kittui.TextID = "acl.nosuchentry"
	textACLFix         kittui.TextID = "acl.fix"
)

func aclEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyACL: "access list",

		textFolderACLHead:        "Extra rights (ACL) for single users and groups:",
		textFolderACLDefaultHead: "New files and folders inside get these extra rights:",
		textFolderACLNone:        "No extra entries, only the usual rights.",
		textFolderACLMask: "With an ACL, the group level above is the upper limit: no entry here can grant more than the group " +
			"level, and the group itself is held to it too.",
		textACLEntryUser:    "User %s may: %s (%s)",
		textACLEntryGroup:   "Group %s may: %s (%s)",
		textACLLimitedUser:  "User %s is given %s (%s), but the group level limits this to: %s (%s)",
		textACLLimitedGroup: "Group %s is given %s (%s), but the group level limits this to: %s (%s)",
		textACLRead:         "read",
		textACLWrite:        "write",
		textACLExecute:      "execute",
		textACLNoEntry:      "no entry",
		textACLWhoUser:      "user %s",
		textACLWhoGroup:     "group %s",
		textACLScopeAccess:  "this folder",
		textACLScopeDefault: "new files and folders inside it",
		textACLRemove:       "remove the entry",

		textTitleChangeACL: "Access list of %s",
		textLeadACL: "Give one more user or group rights to this folder, change what they may do, or remove their entry. " +
			"These come on top of owner, group and everyone else.",
		textFieldACLScope:  "Applies to",
		textFieldACLWho:    "User or group",
		textFieldACLMay:    "May",
		textHintACLScope:   "This folder, or the rights that new files and folders inside it start with.",
		textHintACLWho:     "One entry at a time. Run the form again for more.",
		textHintACLMay:     "nothing, read, read and write, or remove the entry.",
		textAskACL:         "Change who may use %s: for %s, %s. Now: %s. Afterwards: %s.",
		textACLMaskNote:    "If the entry needs more than the group level allows now, the group level is raised to match; it is never lowered.",
		textACLNoNames:     "There is no user or group to give rights to.",
		textACLNoSuchEntry: "%s has no entry to remove.",
		textACLFix:         "Choose another entry or another setting.",
	}
}

func aclGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyACL: "Zugriffsliste",

		textFolderACLHead:        "Zusätzliche Rechte (ACL) für einzelne Benutzer und Gruppen:",
		textFolderACLDefaultHead: "Neue Dateien und Ordner darin erhalten diese zusätzlichen Rechte:",
		textFolderACLNone:        "Keine zusätzlichen Einträge, nur die üblichen Rechte.",
		textFolderACLMask: "Mit einer ACL ist die Stufe der Gruppe oben die Obergrenze: Kein Eintrag hier kann mehr erlauben als die " +
			"Stufe der Gruppe, und die Gruppe selbst ist ebenfalls daran gebunden.",
		textACLEntryUser:    "Benutzer %s darf: %s (%s)",
		textACLEntryGroup:   "Gruppe %s darf: %s (%s)",
		textACLLimitedUser:  "Benutzer %s erhält %s (%s), die Stufe der Gruppe begrenzt das aber auf: %s (%s)",
		textACLLimitedGroup: "Gruppe %s erhält %s (%s), die Stufe der Gruppe begrenzt das aber auf: %s (%s)",
		textACLRead:         "lesen",
		textACLWrite:        "schreiben",
		textACLExecute:      "ausführen",
		textACLNoEntry:      "kein Eintrag",
		textACLWhoUser:      "Benutzer %s",
		textACLWhoGroup:     "Gruppe %s",
		textACLScopeAccess:  "diesen Ordner",
		textACLScopeDefault: "neue Dateien und Ordner darin",
		textACLRemove:       "Eintrag entfernen",

		textTitleChangeACL: "Zugriffsliste von %s",
		textLeadACL: "Gib einem weiteren Benutzer oder einer Gruppe Rechte an diesem Ordner, ändere, was sie dürfen, oder entferne ihren Eintrag. " +
			"Das kommt zu Besitzer, Gruppe und allen anderen hinzu.",
		textFieldACLScope:  "Gilt für",
		textFieldACLWho:    "Benutzer oder Gruppe",
		textFieldACLMay:    "Darf",
		textHintACLScope:   "Diesen Ordner, oder die Rechte, mit denen neue Dateien und Ordner darin beginnen.",
		textHintACLWho:     "Immer ein Eintrag. Für weitere öffne das Formular erneut.",
		textHintACLMay:     "nichts, lesen, lesen und schreiben, oder den Eintrag entfernen.",
		textAskACL:         "Ändern, wer %s nutzen darf: für %s, %s. Jetzt: %s. Danach: %s.",
		textACLMaskNote:    "Braucht der Eintrag mehr, als die Stufe der Gruppe jetzt erlaubt, wird die Stufe der Gruppe angehoben. Sie wird nie gesenkt.",
		textACLNoNames:     "Es gibt keinen Benutzer und keine Gruppe, denen sich Rechte geben lassen.",
		textACLNoSuchEntry: "%s hat keinen Eintrag, der sich entfernen ließe.",
		textACLFix:         "Wähle einen anderen Eintrag oder eine andere Einstellung.",
	}
}
