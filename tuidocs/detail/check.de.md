---
title: Prüfung eines Stacks
keywords: [Prüfung, HTTP, Container, Bereit innerhalb]
---
# Prüfung eines Stacks

Dieses Formular legt fest, wann der Stack nach einem Deploy als gesund gilt. Das Speichern ändert nur die Prüfung. Die Prüfung wirkt ab dem nächsten Deploy, der Vergleich ab der nächsten Übernahme.

- Das Formular ist eine Seite der Stack-Details und liest die Einstellungen bei jedem Öffnen neu. Seine Felder stehen sofort da, {down} oder ein Klick führt hinein, und {checkform} öffnet es mit dem Fokus darin.
- {next} und {prev} wechseln zwischen den Feldern. {enter} wählt in einem Auswahlfeld an oder aus.
- Container-Prüfung: An heißt, der Stack gilt nur als gesund, solange alle seine Container laufen.
- HTTP-Prüfung: An heißt, die Adresse oder der Dienst darunter muss wie erwartet antworten. Aus lässt die Felder darunter unbeachtet.
- Adresse (URL): eine absolute http- oder https-URL. Erwarteter Status: 100 bis 599, Standard 200. Bereit innerhalb: wie lange ein Lauf nach dem Start auf die Bereitschaft des Stacks wartet, von 1s bis 60m, zum Beispiel 5m.
- Dienst, Port des Dienstes, Pfad, Schema: statt einer Adresse ein Dienst der Compose-Datei und der Port, auf dem er im Container lauscht, bei jeder Prüfung neu aufgelöst, ohne Proxy und DNS. Der Pfad ist standardmäßig /, https prüft das Zertifikat nicht. Eine rootless Engine braucht den Port veröffentlicht. Nenne entweder eine Adresse oder einen Dienst.
- Antwort muss enthalten und Antwort darf nicht enthalten: optionale feste Texte bis 1024 Byte, geprüft in den ersten 64 KiB der Antwort. Groß- und Kleinschreibung zählt. Die Prüfung ist nur grün, wenn der Status und beide Texte passen. Ein Fehlschlag nennt die fehlende Bedingung, nie den Inhalt der Antwort.
- Images bei Übernahme vergleichen: An heißt, eine Übernahme von Versionen in diesen Stack wird verweigert, wenn seine Images nicht die der Quelle sind, nach Fingerabdruck. Standardmäßig aus.
- Vorgeschlagene Prüfung: Für einen Stack ohne HTTP-Prüfung listet das Formular Vorschläge für einen Dienst mit Port, gekennzeichnet als nicht gespeichert. Ein Vorschlag aus der Liste bekannter Images nennt einen Pfad und Texte, die zeigen, dass die Anwendung bereit ist. Einer für ein unbekanntes Image prüft nur, dass etwas antwortet, und ist als schwach gekennzeichnet. Wähle ihn im letzten Feld, um die Felder darüber zu füllen. Er wird erst durch Speichern zur Prüfung. {checkprobe} fragt den Container des Stacks einmal mit dem gewählten Vorschlag ab und zeigt nur den Status und ob die Texte gefunden wurden, nie die Antwort.
- {save} prüft die Werte und öffnet eine Frage, die nur die geänderten Felder mit altem und neuem Wert nennt. Ein Speichern ohne Änderung wird abgewiesen.
- {yes} committet die neuen Einstellungen im Stack-Ordner und pusht, wo der Ordner ein Remote hat. {no} oder {enter} bricht ab.
- {back} verwirft die Änderungen und führt zur Unterreiter-Zeile. Bei Änderungen fragt es zuerst, ebenso ein Wechsel der Seite oder des Bereichs.

Was die HTTP-Prüfung für die Beobachtung nach einem Major-Update bedeutet, steht beim Feld Beobachtung im Formular Update-Regeln.

Details: `qhost help stack-settings`, `qhost help promote`
