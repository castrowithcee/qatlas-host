package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the profile source on the Profiles page.
const (
	textSourceHeading            kittui.TextID = "profile.source.heading"
	textSourceNone               kittui.TextID = "profile.source.none"
	textSourceUnreachable        kittui.TextID = "profile.source.unreachable"
	textSourceFolder             kittui.TextID = "profile.source.folder"
	textSourceServer             kittui.TextID = "profile.source.server"
	textSourceState              kittui.TextID = "profile.source.state"
	textSourceNotRead            kittui.TextID = "profile.source.notread"
	textSourceError              kittui.TextID = "profile.source.error"
	textSourceFiles              kittui.TextID = "profile.source.files"
	textSourceSkipped            kittui.TextID = "profile.source.skipped"
	textSourceKey                kittui.TextID = "profile.source.key"
	textSourceHostKey            kittui.TextID = "profile.source.hostkey"
	textOrigin                   kittui.TextID = "profile.origin"
	textStateCurrent             kittui.TextID = "profile.state.current"
	textStateNewer               kittui.TextID = "profile.state.newer"
	textStateGone                kittui.TextID = "profile.state.gone"
	textStateUnknown             kittui.TextID = "profile.state.unknown"
	textStateUnknownWhy          kittui.TextID = "profile.state.unknownwhy"
	textKeyProfileSource         kittui.TextID = "key.profilesource"
	textKeyProfileSourceEnd      kittui.TextID = "key.profilesourceend"
	textKeyProfileTake           kittui.TextID = "key.profiletake"
	textTitleProfileSource       kittui.TextID = "title.profilesource"
	textTitleProfileSourceRemove kittui.TextID = "title.profilesourceremove"
	textTitleProfileTake         kittui.TextID = "title.profiletake"
	textFieldProfileSource       kittui.TextID = "field.profilesource"
	textHintProfileSource        kittui.TextID = "hint.profilesource"
	textLeadProfileSource        kittui.TextID = "lead.profilesource"
	textProblemProfileSource     kittui.TextID = "problem.profilesource"
	textAskSourceProbe           kittui.TextID = "ask.sourceprobe"
	textWhatSourceProbe          kittui.TextID = "what.sourceprobe"
	textAskSourceChanged         kittui.TextID = "ask.sourcechanged"
	textWhatSourceChanged        kittui.TextID = "what.sourcechanged"
	textAskSourceSetFolder       kittui.TextID = "ask.sourcesetfolder"
	textWhatSourceSetFolder      kittui.TextID = "what.sourcesetfolder"
	textAskSourceSetServer       kittui.TextID = "ask.sourcesetserver"
	textWhatSourceSetServer      kittui.TextID = "what.sourcesetserver"
	textLeadHostKey              kittui.TextID = "lead.sourcehostkey"
	textLeadHostKeyPinned        kittui.TextID = "lead.sourcehostkeypinned"
	textLeadHostKeyCompare       kittui.TextID = "lead.sourcehostkeycompare"
	textDoneSourceSet            kittui.TextID = "done.sourceset"
	textDoneSourceKey            kittui.TextID = "done.sourcekey"
	textDoneSourceSetFolder      kittui.TextID = "done.sourcesetfolder"
	textAskSourceRemove          kittui.TextID = "ask.sourceremove"
	textWhatSourceRemove         kittui.TextID = "what.sourceremove"
	textDoneSourceRemoved        kittui.TextID = "done.sourceremoved"
	textAskSourceFetch           kittui.TextID = "ask.sourcefetch"
	textWhatSourceFetch          kittui.TextID = "what.sourcefetch"
	textSourceFetchFailed        kittui.TextID = "profile.source.fetchfailed"
	textDoneSourceFetched        kittui.TextID = "done.sourcefetched"
	textFieldProfileFile         kittui.TextID = "field.profilefile"
	textHintProfileFile          kittui.TextID = "hint.profilefile"
	textLeadProfileTake          kittui.TextID = "lead.profiletake"
	textTakeNoFit                kittui.TextID = "profile.take.nofit"
	textTakeDiff                 kittui.TextID = "profile.take.diff"
	textTakeSame                 kittui.TextID = "profile.take.same"
	textAskProfileTake           kittui.TextID = "ask.profiletake"
	textWhatProfileTake          kittui.TextID = "what.profiletake"
)

func profileSourceEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textSourceHeading:            "Profile source",
		textSourceNone:               "No profile source is set. A source is one Git repository, on this host or on a Git server, that profiles are taken from. Without one, profiles come only from files you assign by hand.",
		textSourceUnreachable:        "The host service does not answer (%s), so the profile source cannot be shown. The rest of this page works as before.",
		textSourceFolder:             "Source: %s (a folder on this host)",
		textSourceServer:             "Source: %s (a Git server, reached over SSH)",
		textSourceState:              "Last state: commit %s, read %s",
		textSourceNotRead:            "Not read yet. Fetch it now to read it.",
		textSourceError:              "The last attempt (%s) failed, and the last good state stays: %s",
		textSourceFiles:              "Files that can be profiles: %d, of them %d do not fit the profile format",
		textSourceSkipped:            "%d more YAML files are left out because of their name, because they are links, or because of the limit of 100 files.",
		textSourceKey:                "Deploy key: enter it on the Git platform for this repository, with read access only. %s",
		textSourceHostKey:            "Host key of the server, confirmed by you: %s",
		textOrigin:                   "File %s from the source, commit %s: %s",
		textStateCurrent:             "unchanged",
		textStateNewer:               "a new state is available",
		textStateGone:                "removed in the repository",
		textStateUnknown:             "state unknown",
		textStateUnknownWhy:          "state unknown: %s",
		textKeyProfileSource:         "source",
		textKeyProfileSourceEnd:      "end source",
		textKeyProfileTake:           "take",
		textTitleProfileSource:       "Profile source",
		textTitleProfileSourceRemove: "End the profile source",
		textTitleProfileTake:         "Take a profile from the source",
		textFieldProfileSource:       "Source",
		textHintProfileSource:        "an SSH address such as user@host:path, or the absolute path of a repository on this host",
		textLeadProfileSource:        "This replaces the source that is set. Layers keep the profiles they have, and a new state of the repository is only shown, never taken without your confirmation.",
		textProblemProfileSource:     "Enter an SSH address or the absolute path of a folder, without spaces.",
		textAskSourceProbe:           "Read the host key of the Git server of %s?",
		textWhatSourceProbe:          "The command connects to the server only to ask for its host key, so that you can compare it with the Git platform. Nothing is stored and nothing changes on this host.",
		textAskSourceChanged:         "The host key of the Git server of %s is not the one you confirmed before. Continue?",
		textWhatSourceChanged:        "Do not accept a changed key unless the operator of the Git platform confirms it. The next step asks you to type the fingerprint the server shows.",
		textAskSourceSetFolder:       "Take profiles from the folder %s on this host?",
		textWhatSourceSetFolder:      "The host service reads what is committed on the checked-out branch of the repository once an hour, as the user qhost, and never changes the folder. The user qhost must be able to read it. No layer gets another profile by this.",
		textAskSourceSetServer:       "Take profiles from the Git repository %s?",
		textWhatSourceSetServer:      "The host service reads the repository once an hour over SSH with a deploy key of its own and never writes to it. Yes confirms the host key shown above and stores it. No layer gets another profile by this. Afterwards enter the public key on the Git platform and fetch.",
		textLeadHostKey:              "Host key of %s: %s, fingerprint %s",
		textLeadHostKeyPinned:        "You confirmed exactly this host key before.",
		textLeadHostKeyCompare:       "Compare the fingerprint with the Git platform before you answer yes.",
		textDoneSourceSet:            "The profile source is set.",
		textDoneSourceKey:            "Enter the public key shown on this page on the Git platform as a deploy key with read access, then fetch.",
		textDoneSourceSetFolder:      "The profile source is set. Fetch it to read it now.",
		textAskSourceRemove:          "End the profile source?",
		textWhatSourceRemove:         "Its deploy key, its confirmed host key and the copy the host service keeps are deleted. The repository and the profiles of the layers stay. Remove the deploy key on the Git platform yourself.",
		textDoneSourceRemoved:        "The profile source is gone.",
		textAskSourceFetch:           "Read the profile source now?",
		textWhatSourceFetch:          "The host service reads the repository now instead of at the next hour. It only reads: nothing is pushed or committed, and no layer gets another profile.",
		textSourceFetchFailed:        "The profile source cannot be read. The last good state stays.",
		textDoneSourceFetched:        "The profile source was read, commit %s.",
	}
}

func profileSourceGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textSourceHeading:            "Profilquelle",
		textSourceNone:               "Keine Profilquelle eingerichtet. Eine Quelle ist ein Git-Repository auf diesem Host oder auf einem Git-Server, aus dem Profile übernommen werden. Ohne Quelle kommen Profile nur aus Dateien, die du von Hand zuweist.",
		textSourceUnreachable:        "Der Host-Dienst antwortet nicht (%s), deshalb lässt sich die Profilquelle nicht anzeigen. Der Rest der Seite funktioniert wie bisher.",
		textSourceFolder:             "Quelle: %s (ein Ordner auf diesem Host)",
		textSourceServer:             "Quelle: %s (ein Git-Server, erreicht über SSH)",
		textSourceState:              "Letzter Stand: Commit %s, abgerufen %s",
		textSourceNotRead:            "Noch nicht abgerufen. Rufe sie jetzt ab, um sie zu lesen.",
		textSourceError:              "Der letzte Versuch (%s) ist fehlgeschlagen, der letzte gute Stand bleibt erhalten: %s",
		textSourceFiles:              "Dateien, die Profile sein können: %d, davon passen %d nicht zum Profilformat",
		textSourceSkipped:            "%d weitere YAML-Dateien bleiben außen vor, wegen ihres Namens, weil sie Links sind oder wegen der Grenze von 100 Dateien.",
		textSourceKey:                "Deploy-Schlüssel: Trage ihn auf der Git-Plattform für dieses Repository ein, nur mit Lesezugriff. %s",
		textSourceHostKey:            "Hostschlüssel des Servers, von dir bestätigt: %s",
		textOrigin:                   "Datei %s aus der Quelle, Commit %s: %s",
		textStateCurrent:             "unverändert",
		textStateNewer:               "ein neuer Stand ist verfügbar",
		textStateGone:                "im Repository entfernt",
		textStateUnknown:             "Stand unbekannt",
		textStateUnknownWhy:          "Stand unbekannt: %s",
		textKeyProfileSource:         "Quelle",
		textKeyProfileSourceEnd:      "Quelle beenden",
		textKeyProfileTake:           "übernehmen",
		textTitleProfileSource:       "Profilquelle",
		textTitleProfileSourceRemove: "Profilquelle beenden",
		textTitleProfileTake:         "Profil aus der Quelle übernehmen",
		textFieldProfileSource:       "Quelle",
		textHintProfileSource:        "eine SSH-Adresse wie user@host:pfad oder der absolute Pfad eines Repositorys auf diesem Host",
		textLeadProfileSource:        "Das ersetzt die eingerichtete Quelle. Die Ebenen behalten ihre Profile, und ein neuer Stand des Repositorys wird nur angezeigt und nie ohne deine Bestätigung übernommen.",
		textProblemProfileSource:     "Gib eine SSH-Adresse oder den absoluten Pfad eines Ordners ein, ohne Leerzeichen.",
		textAskSourceProbe:           "Den Hostschlüssel des Git-Servers von %s lesen?",
		textWhatSourceProbe:          "Der Befehl verbindet sich nur mit dem Server, um seinen Hostschlüssel zu erfragen, damit du ihn mit der Git-Plattform vergleichen kannst. Es wird nichts gespeichert und nichts auf diesem Host geändert.",
		textAskSourceChanged:         "Der Hostschlüssel des Git-Servers von %s ist nicht der, den du früher bestätigt hast. Fortfahren?",
		textWhatSourceChanged:        "Nimm einen geänderten Schlüssel nur an, wenn der Betreiber der Git-Plattform ihn bestätigt. Im nächsten Schritt tippst du den Fingerabdruck ein, den der Server zeigt.",
		textAskSourceSetFolder:       "Profile aus dem Ordner %s auf diesem Host beziehen?",
		textWhatSourceSetFolder:      "Der Host-Dienst liest einmal pro Stunde, was auf dem ausgecheckten Branch des Repositorys committet ist, als Benutzer qhost, und ändert den Ordner nie. Der Benutzer qhost muss ihn lesen können. Keine Ebene bekommt dadurch ein anderes Profil.",
		textAskSourceSetServer:       "Profile aus dem Git-Repository %s beziehen?",
		textWhatSourceSetServer:      "Der Host-Dienst liest das Repository einmal pro Stunde über SSH mit einem eigenen Deploy-Schlüssel und schreibt nie hinein. Ja bestätigt den oben gezeigten Hostschlüssel und speichert ihn. Keine Ebene bekommt dadurch ein anderes Profil. Danach trägst du den öffentlichen Schlüssel auf der Git-Plattform ein und rufst ab.",
		textLeadHostKey:              "Hostschlüssel von %s: %s, Fingerabdruck %s",
		textLeadHostKeyPinned:        "Genau diesen Hostschlüssel hast du früher bestätigt.",
		textLeadHostKeyCompare:       "Vergleiche den Fingerabdruck mit der Git-Plattform, bevor du mit Ja antwortest.",
		textDoneSourceSet:            "Die Profilquelle ist eingerichtet.",
		textDoneSourceKey:            "Trage den öffentlichen Schlüssel von dieser Seite auf der Git-Plattform als Deploy-Schlüssel mit Lesezugriff ein und rufe dann ab.",
		textDoneSourceSetFolder:      "Die Profilquelle ist eingerichtet. Rufe sie ab, um sie jetzt zu lesen.",
		textAskSourceRemove:          "Die Profilquelle beenden?",
		textWhatSourceRemove:         "Ihr Deploy-Schlüssel, ihr bestätigter Hostschlüssel und die Kopie des Host-Dienstes werden gelöscht. Das Repository und die Profile der Ebenen bleiben. Den Deploy-Schlüssel entfernst du selbst auf der Git-Plattform.",
		textDoneSourceRemoved:        "Die Profilquelle ist weg.",
		textAskSourceFetch:           "Die Profilquelle jetzt lesen?",
		textWhatSourceFetch:          "Der Host-Dienst liest das Repository jetzt statt zur nächsten Stunde. Er liest nur: Es wird nichts gepusht oder committet, und keine Ebene bekommt ein anderes Profil.",
		textSourceFetchFailed:        "Die Profilquelle lässt sich nicht lesen. Der letzte gute Stand bleibt erhalten.",
		textDoneSourceFetched:        "Die Profilquelle wurde gelesen, Commit %s.",
	}
}

func profileTakeEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldProfileFile: "File of the source",
		textHintProfileFile:  "only files that fit the profile format are offered",
		textLeadProfileTake:  "The next step shows what changes in the profile of the layer, with the commit, before anything is taken. The layer gets exactly that file at that commit.",
		textTakeNoFit:        "The file %s does not fit as a stored profile and is not taken.",
		textTakeDiff:         "Difference of the layer %s: file %s at commit %s",
		textTakeSame:         "The profile of the layer %s is this file already. Taking it only records where it came from.",
		textAskProfileTake:   "Give the layer %s the file %s at commit %s?",
		textWhatProfileTake:  "The file is copied to the profile folder of Qatlas Host and replaces the profile of the layer %s, and its file and commit are recorded next to it. Nothing else on the host changes, and the change can be undone from the journal on Host > Changes.",
	}
}

func profileTakeGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldProfileFile: "Datei der Quelle",
		textHintProfileFile:  "angeboten werden nur Dateien, die zum Profilformat passen",
		textLeadProfileTake:  "Der nächste Schritt zeigt mit dem Commit, was sich im Profil der Ebene ändert, bevor etwas übernommen wird. Die Ebene bekommt genau diese Datei in diesem Commit.",
		textTakeNoFit:        "Die Datei %s passt nicht als gespeichertes Profil und wird nicht übernommen.",
		textTakeDiff:         "Unterschied der Ebene %s: Datei %s im Commit %s",
		textTakeSame:         "Das Profil der Ebene %s ist schon diese Datei. Beim Übernehmen wird nur vermerkt, woher es kommt.",
		textAskProfileTake:   "Der Ebene %s die Datei %s im Commit %s geben?",
		textWhatProfileTake:  "Die Datei wird in den Profilordner von Qatlas Host kopiert und ersetzt das Profil der Ebene %s, und ihre Datei und ihr Commit werden daneben vermerkt. Sonst ändert sich nichts am Host, und die Änderung lässt sich im Journal unter Host > Änderungen zurücknehmen.",
	}
}
