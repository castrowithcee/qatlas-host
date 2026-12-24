package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the Profiles page of the Settings area.
const (
	textPageProfiles          kittui.TextID = "page.profiles"
	textLayerBase             kittui.TextID = "profile.layer.base"
	textLayerRole             kittui.TextID = "profile.layer.role"
	textLayerDeviation        kittui.TextID = "profile.layer.deviation"
	textLayerBaseMeaning      kittui.TextID = "profile.meaning.base"
	textLayerRoleMeaning      kittui.TextID = "profile.meaning.role"
	textLayerDeviationMeaning kittui.TextID = "profile.meaning.deviation"
	textProfileLayers         kittui.TextID = "profile.layers"
	textProfileWanted         kittui.TextID = "profile.wanted"
	textProfileNone           kittui.TextID = "profile.none"
	textProfileAssigned       kittui.TextID = "profile.assigned"
	textProfileProblem        kittui.TextID = "profile.problem"
	textProfileEmpty          kittui.TextID = "profile.empty"
	textProfileBlock          kittui.TextID = "profile.block"
	textProfileNote           kittui.TextID = "profile.note"
	textKeyProfileAssign      kittui.TextID = "key.profileassign"
	textKeyProfileRemove      kittui.TextID = "key.profileremove"
	textTitleProfileAssign    kittui.TextID = "title.profileassign"
	textTitleProfileRemove    kittui.TextID = "title.profileremove"
	textLeadProfileAssign     kittui.TextID = "lead.profileassign"
	textFieldProfileLayer     kittui.TextID = "field.profilelayer"
	textHintProfileLayer      kittui.TextID = "hint.profilelayer"
	textFieldProfilePath      kittui.TextID = "field.profilepath"
	textHintProfilePath       kittui.TextID = "hint.profilepath"
	textProblemProfileFile    kittui.TextID = "problem.profilefile"
	textProblemProfileLayer   kittui.TextID = "problem.profilelayer"
	textProblemProfileInvalid kittui.TextID = "problem.profileinvalid"
	textAskProfileAssign      kittui.TextID = "ask.profileassign"
	textWhatProfileAssign     kittui.TextID = "what.profileassign"
	textWhatProfileReplace    kittui.TextID = "what.profilereplace"
	textAskProfileRemove      kittui.TextID = "ask.profileremove"
	textWhatProfileRemove     kittui.TextID = "what.profileremove"
)

func profilesEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageProfiles:          "Profiles",
		textLayerBase:             "Base",
		textLayerRole:             "Role",
		textLayerDeviation:        "Deviation",
		textLayerBaseMeaning:      "What every host needs, such as the admin, SSH hardening, the firewall and automatic updates.",
		textLayerRoleMeaning:      "The purpose of this host, such as a web host with Docker and a reverse proxy.",
		textLayerDeviationMeaning: "What only this host has differently or additionally.",
		textProfileLayers:         "Layers",
		textProfileWanted:         "Wanted state and where it comes from",
		textProfileNone:           "no profile",
		textProfileAssigned:       "profile assigned",
		textProfileProblem:        "The profiles cannot be merged: %s Replace or remove the profile that is named.",
		textProfileEmpty:          "No profile is assigned, so the host has no wanted state.",
		textProfileBlock:          "%s, from the layer %s: %s",
		textProfileNote: "A higher layer that holds a building block replaces it as a whole, so each block comes from exactly one layer. " +
			"The ports of the firewall mean exactly these ports: everything else is closed. A list of recipes means at least these recipes: " +
			"Qatlas Host never removes a recipe because a profile does not name it. An assigned profile changes nothing on the host by itself: Qatlas Host compares it with the host and changes something only after your confirmation.",
		textKeyProfileAssign:      "assign",
		textKeyProfileRemove:      "remove",
		textTitleProfileAssign:    "Assign a profile",
		textTitleProfileRemove:    "Remove a profile",
		textLeadProfileAssign:     "A layer has one profile. Assigning replaces the one it has. The file is checked first, and a profile with a password is refused.",
		textFieldProfileLayer:     "Layer",
		textHintProfileLayer:      "base is for every host, role for its purpose, deviation for what only this host has",
		textFieldProfilePath:      "Profile file",
		textHintProfilePath:       "the path of the file that holds the profile",
		textProblemProfileFile:    "The file cannot be read. Check the path and the permissions.",
		textProblemProfileLayer:   "Choose one of the layers.",
		textProblemProfileInvalid: "The file does not fit the profile format: %s",
		textAskProfileAssign:      "Assign the profile %s to the layer %s?",
		textWhatProfileAssign:     "The file is copied to the profile folder of Qatlas Host, which only changes what the Profiles page shows. Nothing else on the host changes.",
		textWhatProfileReplace:    "The layer %s has a profile already, and this one replaces it.",
		textAskProfileRemove:      "Remove the profile of the layer %s?",
		textWhatProfileRemove:     "Only the assignment goes. Nothing else on the host changes, and the change can be undone from the journal on Host > Changes.",
	}
}

func profilesGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageProfiles:          "Profile",
		textLayerBase:             "Grundlage",
		textLayerRole:             "Rolle",
		textLayerDeviation:        "Abweichung",
		textLayerBaseMeaning:      "Was jeder Host braucht, etwa Admin, SSH-Härtung, Firewall und automatische Updates.",
		textLayerRoleMeaning:      "Der Zweck dieses Hosts, etwa ein Web-Host mit Docker und Reverse Proxy.",
		textLayerDeviationMeaning: "Was nur dieser Host anders oder zusätzlich hat.",
		textProfileLayers:         "Ebenen",
		textProfileWanted:         "Soll und seine Herkunft",
		textProfileNone:           "kein Profil",
		textProfileAssigned:       "Profil zugewiesen",
		textProfileProblem:        "Die Profile lassen sich nicht zusammenführen: %s Ersetze oder entferne das genannte Profil.",
		textProfileEmpty:          "Kein Profil zugewiesen, der Host hat also kein Soll.",
		textProfileBlock:          "%s, aus der Ebene %s: %s",
		textProfileNote: "Eine höhere Ebene, die einen Baustein enthält, ersetzt ihn ganz, also kommt jeder Baustein aus genau einer Ebene. " +
			"Die Ports der Firewall gelten genau so: alles andere ist geschlossen. Eine Liste von Rezepten heißt mindestens diese Rezepte: " +
			"Qatlas Host entfernt nie ein Rezept, weil es im Profil fehlt. Ein zugewiesenes Profil ändert allein nichts am Host: Qatlas Host vergleicht es mit dem Host und ändert erst nach deiner Bestätigung etwas.",
		textKeyProfileAssign:      "zuweisen",
		textKeyProfileRemove:      "entfernen",
		textTitleProfileAssign:    "Profil zuweisen",
		textTitleProfileRemove:    "Profil entfernen",
		textLeadProfileAssign:     "Eine Ebene hat ein Profil. Zuweisen ersetzt das vorhandene. Die Datei wird zuerst geprüft, ein Profil mit Passwort wird abgelehnt.",
		textFieldProfileLayer:     "Ebene",
		textHintProfileLayer:      "Grundlage gilt für jeden Host, Rolle für seinen Zweck, Abweichung für das, was nur dieser Host hat",
		textFieldProfilePath:      "Profildatei",
		textHintProfilePath:       "der Pfad der Datei, die das Profil enthält",
		textProblemProfileFile:    "Die Datei lässt sich nicht lesen. Prüfe Pfad und Rechte.",
		textProblemProfileLayer:   "Wähle eine der Ebenen.",
		textProblemProfileInvalid: "Die Datei passt nicht zum Profilformat: %s",
		textAskProfileAssign:      "Das Profil %s der Ebene %s zuweisen?",
		textWhatProfileAssign:     "Die Datei wird in den Profilordner von Qatlas Host kopiert, das ändert nur, was die Seite Profile zeigt. Sonst ändert sich nichts am Host.",
		textWhatProfileReplace:    "Die Ebene %s hat schon ein Profil, dieses ersetzt es.",
		textAskProfileRemove:      "Das Profil der Ebene %s entfernen?",
		textWhatProfileRemove:     "Nur die Zuweisung geht. Sonst ändert sich nichts am Host, und die Änderung lässt sich im Journal unter Host > Änderungen zurücknehmen.",
	}
}
