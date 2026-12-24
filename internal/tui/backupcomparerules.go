package tui

// compareRule is the German wording of a rule of the comparison: n values fill text and advice by position, so a
// finding with another number of values keeps its English text.
type compareRule struct {
	n            int
	text, advice string
}

var compareRules = map[string]compareRule{
	"account-number": {2, "Die Nummern von %[1]s Konten sind hier von anderen Konten belegt (%[2]s): Dateien würden der falschen Person gehören, wenn sie unverändert kopiert würden.",
		"Das Konto kommt mit einer neuen Nummer zurück, und die Besitzer seiner Dateien werden bei der Wiederherstellung umgeschrieben."},
	"account-uid": {2, "Hier gibt es %[1]s Konten mit anderen Nummern (%[2]s).",
		"Das Konto behält die Nummer dieses Servers, die Besitzer wiederhergestellter Dateien werden umgeschrieben."},
	"group-number": {2, "Die Nummern von %[1]s Gruppen sind hier von anderen Gruppen belegt (%[2]s).",
		"Die Gruppe kommt mit einer neuen Nummer zurück, und die Gruppenbesitzer ihrer Dateien werden bei der Wiederherstellung umgeschrieben."},
	"ports": {1, "Der alte Server hörte auf %[1]s, was hier schon etwas nutzt: Ein wiederhergestellter Stack startet womöglich nicht.",
		"Lege den Stack auf einen anderen Port oder beende, was hier lauscht, bevor du ihn startest."},
	"ssh-port": {2, "SSH hörte auf dem alten Server auf %[1]s und hört hier auf %[2]s.",
		"Lass den SSH-Port dieses Servers offen: Die Firewall-Regeln kommen zuletzt zurück, mit einer Frist, sie zurückzunehmen."},
	"memory-unknown": {2, "Der Stand hat keinen Verlauf des Speichers, der alte Server hatte %[1]s, dieser hat %[2]s: Die Größe allein sagt wenig über den Bedarf.",
		"Prüfe den wirklichen Bedarf der Stacks, bevor du dich auf die Größe verlässt."},
	"memory": {3, "Der Spitzenverbrauch an Speicher war %[1]s in %[2]s Tagen, dieser Server hat %[3]s: Es reicht womöglich nicht.",
		"Füge Speicher oder Swap hinzu oder starte weniger Stacks gleichzeitig."},
	"memory-tight": {3, "Der Spitzenverbrauch an Speicher war %[1]s in %[2]s Tagen, dieser Server hat %[3]s: Es passt mit wenig Reserve.",
		"Beobachte den Speicher nach der Wiederherstellung."},
	"swap": {2, "Der Swap-Verbrauch erreichte %[1]s, dieser Server hat %[2]s Swap.", "Füge Swap hinzu, wenn die Stacks an die Speichergrenze stoßen."},
	"cpu": {3, "Die CPU-Last erreichte %[1]s Kerne in %[2]s Tagen, dieser Server hat %[3]s: An der Spitze ist er womöglich zu langsam.",
		"Rechne an der Spitze mit langsamerer Arbeit oder wähle einen Server mit mehr Kernen."},
	"cpu-tight": {3, "Die CPU-Last erreichte %[1]s Kerne in %[2]s Tagen, dieser Server hat %[3]s: Es passt mit wenig Reserve.", ""},
	"stack-load": {3, "Der Stack %[1]s der Engine %[2]s braucht allein mehr, als dieser Server hat: %[3]s.",
		"Stelle den Stack nur auf einem Server dieser Größe wieder her, wenn du in Kauf nimmst, dass er langsam läuft oder gestoppt wird."},
	"disk": {3, "Die gesicherten Daten für %[1]s sind bis zu %[2]s groß, dieser Server hat dort %[3]s frei: Sie passen womöglich nicht.",
		"Schaffe Platz auf %[1]s, füge eine Platte hinzu oder stelle weniger wieder her."},
	"disk-tight": {3, "Die gesicherten Daten für %[1]s sind bis zu %[2]s groß, dieser Server hat dort %[3]s frei: Sie füllen ihn fast.",
		"Schaffe vor der Wiederherstellung etwas Platz."},
	"architecture": {2, "Der alte Server lief auf %[1]s, dieser läuft auf %[2]s: Images und Programme für den einen laufen womöglich nicht auf dem anderen.",
		"Lade Images für %[2]s und prüfe eigene Programme."},
	"distribution": {2, "Der alte Server nutzte %[1]s, dieser nutzt %[2]s: Paketnamen, Paketquellen und die Dateien von /etc unterscheiden sich.",
		"Stelle Daten, Stacks und eigene Dateien wieder her und richte Pakete und /etc von Hand ein."},
	"distribution-version": {3, "Der alte Server nutzte %[1]s %[2]s, dieser nutzt %[1]s %[3]s: Pakete und die Dateien von /etc passen womöglich nicht.",
		"Stelle die Daten und eigenen Dateien wieder her und wähle Pakete und Teile von /etc einzeln."},
	"selinux": {2, "SELinux war auf dem alten Server \"%[1]s\" und ist hier \"%[2]s\": Die Labels wiederhergestellter Dateien folgen diesem Server.", ""},
	"timezone": {2, "Der alte Server nutzte die Zeitzone %[1]s, dieser nutzt %[2]s: Geplante Aufträge laufen zu anderen Uhrzeiten.",
		"Prüfe die Zeiten von Timern und Cron-Jobs."},
	"cpu-features": {1, "Die alte CPU hatte %[1]s, diese hat es nicht: Dafür gebaute Programme starten womöglich nicht.",
		"Nutze Images oder Builds ohne diese Befehle oder einen anderen Server."},
	"gpu": {2, "Der alte Server hatte %[1]s GPU, dieser hat %[2]s: Stacks, die eine nutzen, starten womöglich nicht.",
		"Stacks mit GPU brauchen hier eine: Lass sie bei der Wiederherstellung aus oder ändere ihre Einrichtung."},
	"docker-missing": {0, "Der alte Server hatte die System-Docker-Engine, dieser hat keine: Seine Stacks können erst starten, wenn sie eingerichtet ist.",
		"Installiere Docker zuerst mit dem Rezept von Qatlas Host, dann stelle die Stacks wieder her."},
	"docker-older": {3, "Die Engine %[1]s hatte Version %[2]s und hat hier %[3]s: Eine ältere Engine liest womöglich nicht, was eine neuere schrieb.",
		"Aktualisiere Docker vor der Wiederherstellung."},
	"docker-dataroot": {3, "Die Engine %[1]s hatte ihre Daten in %[2]s und hat sie hier in %[3]s.", ""},
	"qhost-version": {2, "Der alte Server nutzte Qatlas Host %[1]s, dieser nutzt %[2]s: Die Zustandsdateien unterscheiden sich womöglich im Format.",
		"Aktualisiere Qatlas Host auf diesem Server auf die neuere Version, bevor du seinen Zustand wiederherstellst."},
	"recipes": {1, "Der alte Server hatte die Rezept-Werkzeuge %[1]s, die hier nicht eingerichtet sind.",
		"Installiere diese Werkzeuge mit ihren Rezepten, bevor du die Stacks wiederherstellst, die sie nutzen."},
	"unavailable": {2, "In der Beschreibung fehlen %[1]s Werte (%[2]s), sie werden nicht verglichen.", ""},
	"origin-same": {0, "Der Stand stammt von diesem Server, daher können Teile von /etc an ihren alten Ort zurückkehren.", ""},
	"origin-other": {0, "Der Stand stammt von einem anderen Server, daher lässt eine Wiederherstellung an den alten Ort die Teile von /etc aus, die zu jenem Server gehören.",
		"Übernimm, was du aus den ausgelassenen Teilen brauchst, von Hand, oder stelle sie in einen anderen Ordner wieder her."},
	"origin-unknown": {0, "Es ist nicht bekannt, ob der Stand von diesem Server stammt, daher gilt er als der eines anderen Servers.", ""},
	// docker-rootless has two wordings with one value each; wordRootless picks by the English text.
}

const (
	rootlessEngineDE   = "Der alte Server hatte die Engine %[1]s, die diesem Server fehlt."
	rootlessAccountsDE = "Der Stand nennt rootless Engines der Konten %[1]s, die diesem Server fehlen."
	rootlessAdviceDE   = "Lege das Konto an und richte seine Engine ein, bevor du seine Stacks wiederherstellst."
)
