---
title: Stack-Details
keywords: [Stack-Details, Versionen, Backups, Webhooks, Freigaben, Update-Regeln]
---
# Stack-Details

Die Details sind die Ansicht eines Stacks und stehen unter Deployment > Stacks, aus welcher Seite du sie auch geöffnet hast. Sie zeigen den Stack, den du in Stacks mit {enter} oder in Container und Läufe mit {stackdetail} gewählt hast: seinen Modus, Zustand und seine Befunde, dann je ein Feld für Image-Versionen, Container, Netz, Changelog, Major, Secrets, Webhooks, Freigaben, Backups, Auslastung, Größe, Letzte Läufe und Funktionen. Oben zeigen Karten, solange sie zutreffen, einen gestoppten Stack, außerhalb von Qatlas Host gestoppte oder gelöschte Container mit Zeitpunkt ({stackstart} in Stacks bringt sie zurück), fehlende Datenordner, gesperrte Ports, einen Ausfall, eine angehaltene Reparatur und was die Seite nicht lesen konnte. {notescollapse} und {notesexpand} lassen die Karten, wie sie sind. Eine Reparatur, eine Beobachtung und übersprungene Versionen stehen auch in den Angaben unter dem Titel. Die Zeile Letztes Fenster nennt das Ergebnis des letzten Wartungsfensters für den Stack mit Zeit, dem Grund eines Überspringens und den Fenstern in Folge, die übersprungen wurden. Sie fehlt, bis ein Fenster dem Stack ein Ergebnis gegeben hat.

- {up}, {down}, {pageup}, {pagedown}, {first} und {last} blättern, und {up} ganz oben führt zur Seitenleiste. {reload} liest alles neu. {back} führt zurück dorthin, wo du sie geöffnet hast.
- Die Felder Changelog und Major halten je Version einen Abschnitt mit ihrem ganzen Text. Die neueste Version jeder Komponente ist offen, die älteren sind eingeklappt. {up} und {down} wechseln auch zwischen den Titelzeilen, {enter} oder ein Klick auf einen Titel klappt einen ein oder aus, {notescollapse} klappt alle ein und {notesexpand} alle aus. Qatlas Host behält, was du geklappt hast, bis du es beendest.

Die Abschnitte der dritten Ebene halten die Seiten Übersicht, Update-Regeln, Backup, Compose und Prüfung. Die Übersicht ist die hier beschriebene Ansicht. Jede andere Seite ist das Formular dieses Teils der Einstellungen: Seine Felder stehen sofort da, und {next}, {enter} oder ein Klick führt hinein. Die Seitenleiste zeigt diese Abschnitte unter dem Stack, dort wählst du sie. {edit}, {backupform}, {composeform} und {checkform} öffnen ihre Seite mit dem Fokus im Formular. Ein Seitenwechsel mit ungespeicherten Änderungen fragt zuerst.

In der Übersicht öffnen diese Tasten ein Formular, eine Liste oder eine Frage. Vor der Antwort ändert sich nichts:

- {updatemajor} aktualisiert einmalig auf die neueste Version außerhalb der Regeln. Es geht nur, solange eine solche Version bekannt ist. Die Obergrenze bleibt.
- {removesettings} entfernt alle Einstellungen des Stacks.
- {datadirs} legt die fehlenden Datenordner an. Es wirkt nur, solange ihre Karte steht.
- {openport} gibt einen Port des Stacks frei, den die Firewall sperrt, nach einem Grund und einer Frage. Es wirkt nur, solange die Karte zu den gesperrten Ports steht.
- {new} setzt ein Secret und {delete} löscht eines.
- {stackupdate} aktualisiert den Stack innerhalb seiner Obergrenze. Es wirkt nur, solange ein Update verfügbar ist.
- {check} fragt die Registries für diesen Stack ab. Es ändert nichts am Stack.
- {restore} stellt ein älteres Backup wieder her.
- {cancelrun} bricht den laufenden Lauf des Stacks nach einer Frage ab. Es wird nur angeboten, solange ein Lauf läuft.
- {stackremove} entfernt den Stack endgültig mit seinen Daten, nachdem du seinen Namen getippt hast. Es wird für Stacks der System-Engine angeboten.
- {rollback} geht auf den Stand vor dem letzten Update zurück. Es braucht einen erfolgreichen Update-Lauf.
- {promote} übernimmt die Versionen eines anderen Stacks.
- {netjoin}, {netleave} und {netadopt} verwalten den Beitritt eines Dienstes zum Proxy-Netz. Sie wirken, wo das Feld Netz einen Zustand zeigt, auf den sie wirken.
- {movecheck} zeigt, was der Umzug des Stacks auf einen anderen Host mitnimmt und was ihn aufhält. Das liest nur.
- {stackexport} schreibt den Stack in eine verschlüsselte Datei, um ihn auf einen anderen Host zu ziehen, nach einer Passphrase und einer Frage.
- {hookadd} und {hookremove} verwalten Webhooks. Sie wirken, sobald ein Webhook-Empfänger eingerichtet ist.
- {grantadd} und {grantremove} verwalten Freigaben.
- {containerlogs} öffnet das Log der Container und {files} die Dateien des Stack-Ordners.
- {statsperiod} wechselt den Zeitraum des Feldes Auslastung. Das liest nur.

Das Feld Major erscheint, solange eine neuere Major-Version bekannt ist. Es listet jedes Major-Release mit seinem Link und einem Auszug zu Breaking Changes und Migration, nie die ganze Note. Der Auszug ist Text des Release-Autors, steht unter einer Zeile, die das sagt, und kann einen Breaking Change übersehen: Lies die vollständigen Notes unter dem Link.

{updatemajor} fragt zuerst. Über der Frage zeigt die Vorschau dieselben Auszüge und sagt, was die Prüfung des Stacks belegt: mit HTTP-Prüfung nur, dass ihr Ziel antwortet oder ihren Text enthält, ohne sie nur, dass die Container laufen. Ein Erfolg belegt keine gelungene Migration. Ja steht, sobald die Notes gelesen sind oder ihr Abruf gescheitert ist. Die Vorschau sagt dann „Release-Notes nicht gelesen“ und zeigt den Link, wenn einer bekannt ist.

Das Feld Auslastung zeigt, was der Stack und jeder seiner Container in den letzten 24 Stunden, 7 Tagen (die erste Wahl), 30 Tagen oder 90 Tagen gebraucht haben: Speicher, CPU und Prozesse, je mit der Spitze und dem Wert, unter dem 95 von 100 Messungen blieben („meist höchstens“), und bei einem Container sein Limit oder „kein Limit“ und den Anteil des Limits, den die Spitze brauchte. Ab 80 % eines Limits ist die Zeile als Warnung markiert. Das Feld sagt auch, wenn ein Limit erreicht wurde, und ab wann es Werte gibt, wenn der Verlauf kürzer ist als der Zeitraum. Bei einem Zeitraum über zwei Tage sind die Werte des ganzen Stacks eine Obergrenze. Bei einem Dienst, der den Verlauf nicht führt, fehlt das Feld. Die CPU steht in Prozent eines Kerns, 100 % ist also ein Kern.

Ein Container, der an mindestens 3 Tagen einer Woche zur selben Uhrzeit (auf 30 Minuten genau) ausfiel, steht als Muster über den Feldern, mit der üblichen Uhrzeit und den letzten Ausfällen. Oft ist ein zeitgesteuerter Job im Container die Ursache. Seine einzelnen Ausfälle meldet Qatlas Host danach alle 7 Tage gesammelt, bis 7 Tage lang keiner mehr kam.

Ein Container, der 10 Minuten lang bei 80% eines Limits oder darüber lag oder dessen Prozess-Limit einen Prozess abgewiesen hat, ist im Feld Funktionen eine Warnung (resource-limit-near) mit einem vorgeschlagenen Limit als Zeile für die Compose-Datei. Die Übersicht nennt den Stack, und die Kanäle bekommen das Ereignis gleichen Namens. Ein Container ohne Limit für Speicher oder Prozesse ist dort nur ein Hinweis (resource-limit-missing) mit einem Vorschlag und steht nicht in der Übersicht.

Das Feld Größe warnt, wenn der freie Platz, an dem Backups liegen, unter dem erwarteten Backup liegt. Es erscheint, sobald der Dienst den Stack gemessen hat.

Details: `qhost help stack-settings`, `qhost help backups`, `man qhost-container-stats`
