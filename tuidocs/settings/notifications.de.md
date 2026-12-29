---
title: Benachrichtigungen
keywords: [Benachrichtigungen, Kanäle, Webhook, Slack, Telegram, SMTP, Ereignisse, Test, Instanz]
---
# Benachrichtigungen

Diese Seite listet die Benachrichtigungskanäle mit Name, Typ, Ereignissen und Ziel. Ein Kanal meldet Ereignisse eines Deploy-Dienstes.

- {up} und {down} wählen einen Kanal.
- {new} legt einen Kanal in zwei Schritten an. Das erste Formular fragt Name, Typ (webhook, slack, telegram oder smtp) und Ereignisse ab. {enter} öffnet die Liste der Typen, {toggle} hakt ein Ereignis an, und keines angehakt heißt alle außer proposal-submitted. {save} führt weiter zu Einstellungen des Kanals, das fragt, was der Typ braucht, die Sofortigen Ereignisse (Ereignisse, die dieser Kanal sofort bekommt, zusätzlich zu rollback-failed und recovery-failed, die immer sofort gehen; ein Webhook hat keine, er bekommt jedes Ereignis sofort) und Logs mitsenden (standardmäßig aus; an fügt rolled-back und rollback-failed die letzten 10 Logzeilen jedes nicht bereiten Containers hinzu, die Secrets der Anwendungen enthalten können und den Host verlassen). {next} und {prev} wechseln zwischen den Feldern, {save} prüft das Formular, {back} verwirft es.
- Ein smtp-Kanal kann seinen E-Mails auch ein eigenes Aussehen geben, alles optional: Absendername (der Anzeigename des Absenders), Akzentfarbe (#rrggbb), Logo (der Pfad einer PNG- oder JPEG-Datei auf diesem Host, höchstens 32 KiB und 1024 mal 1024 Pixel; der Dienst behält eine Kopie) und Fußzeile (eine Zeile am Ende). Ohne sie sehen die E-Mails aus wie bisher. Die Testnachricht zeigt das Aussehen.
- Das letzte {save} fragt, ob der Kanal angelegt wird. {yes} legt ihn an, {no} bricht ab.
- {edit} ändert den gewählten Kanal: seine Ereignisse, Sofortige Ereignisse und die Einstellungen seines Typs, die kein Geheimnis sind, und das eigene Aussehen eines smtp-Kanals. Ein gespeichertes Logo erscheint als gesetzt; so lassen behält es, ein leeres Feld entfernt es, wie bei den anderen Feldern des Aussehens. Unberührte Felder bleiben, wie gespeichert, nichts angehakt lässt die gespeicherte Liste, wie sie ist, und die geheimen Teile bleiben, wie sie sind, und werden nicht abgefragt. {save} fragt, ob der Kanal geändert wird, {yes} ändert ihn.
- {test} fragt, ob eine kurze Testnachricht über den gewählten Kanal gesendet wird, ohne Wiederholung. {yes} sendet sie.
- {delete} fragt, ob der gewählte Kanal mit seinen gespeicherten Geheimnissen entfernt wird. {yes} entfernt ihn.
- Über der Liste sagt die Seite, ob dieser Deploy-Dienst den Kanälen des Hosts folgt. Ein Dienst, der folgt, übergibt seine Ereignisse dem Host-Dienst und sendet nichts über seine eigenen Kanäle, die bleiben, wie sie sind, und ruhen. Ein neuer Dienst der System-Engine folgt, die Instanz einer rootless Engine behält ihre eigenen Kanäle. {followhost} fragt, ob umgeschaltet wird, {yes} schaltet um. Das Umschalten braucht root, ohne root zeigt die Frage den Befehl `sudo qhost notify follow`, der es ausführt. Die Kanäle des Hosts stehen unter Einstellungen > Host-Kanäle.
- {instance} wählt den Deploy-Dienst, dessen Kanäle die Seite zeigt, wo mehrere existieren. {reload} liest die Liste neu.

## Wann eine Nachricht geht

- Wichtige Ereignisse gehen sofort raus: ein Rollback oder eine Reparatur, die fehlgeschlagen ist. Ein Webhook bekommt jedes Ereignis sofort, jeweils als eigene Nachricht.
- Ein Kanal vom Typ slack, telegram oder smtp sammelt alle übrigen Ereignisse. Ab dem ersten wartet er 5 Minuten, für alle Kanäle gleich, und sendet dann, was eingegangen ist, als eine Nachricht mit einer Tabelle aus Gegenstand, Zustand und Zeit (UTC).
- Was sich in diesen 5 Minuten erledigt, fällt aus der Tabelle. Ein Container, der ausfällt und wieder läuft, oder ein Stack, der nicht bereit war und wieder bereit ist, ist am Ende keine Meldung wert, die Nachricht zählt nur, wie viele Ereignisse wegfielen. Bleibt nichts übrig, geht keine Nachricht raus.
- Die Ereignisse eines Laufs, etwa ausgerollt oder Lauf fehlgeschlagen, bleiben immer in der Tabelle.
- resource-limit-near wird wie die übrigen gesammelt: Ein Container lag 10 Minuten lang bei 80% eines Limits oder darüber, oder das Limit seiner Prozesse hat einen Prozess abgewiesen. Es kommt einmal je Container, Ressource und Limit, solange die Lage andauert, auch über einen Neustart des Deploy-Dienstes hinweg, mit der Spitze, dem Limit und einem vorgeschlagenen Limit für die Compose-Datei. Ein Container ohne Limit schickt nichts.
- recurring-failure kommt, wenn ein Container an mindestens 3 Tagen einer Woche zur selben Uhrzeit ausfiel. Seine einzelnen Ausfälle kommen danach auf keinem Kanal mehr einzeln, sondern alle 7 Tage gesammelt, bis 7 Tage lang keiner mehr kam. Helfen die Neustarts nicht (recovery-failed) oder bleibt der Stack 15 Minuten lang nicht bereit, wird das weiter gemeldet. Wählen Sie es zusammen mit container-failed, sonst bleiben diese Ausfälle stumm.
- stopped-outside wird wie die übrigen gesammelt: Container eines Stacks wurden außerhalb von Qatlas Host gestoppt oder gelöscht. Es kommt einmal je Stopp, ist kein Ausfall und hat keine Entwarnung, wenn sie wieder laufen.
- stacks-held wird wie die übrigen gesammelt: Eine Grenze hält neue Stacks einer Quelle an. Es kommt einmal je Vorfall und nennt Quelle, Zahl und Grenze.
- proposal-submitted wird wie die übrigen gesammelt (ein Webhook bekommt jeden sofort): Ein Agent oder eine Leitstelle hat einen neuen Vorschlag gespeichert. Die Nachricht zählt die neuen Vorschläge und nennt zu jedem die Art, den Absender, den Stack oder Bereich und den Ablauf, und sie verweist für die Entscheidung auf Übersicht > Vorschläge. Begründung und Inhalt eines Vorschlags enthält sie nie. Das Ereignis ist aus, solange man es nicht ankreuzt, auch für bestehende Kanäle: Nichts angehakt und ein Kanal, der bisher jedes Ereignis wählte, schließen es nicht ein.
- Sofortige Ereignisse fügen Ereignisse hinzu, die dieser Kanal sofort bekommt, damit du nicht 5 Minuten darauf wartest. Gesammelte Ereignisse liegen nur im Arbeitsspeicher: Hält der Deploy-Dienst an, sendet er sie vorher.

Die geheimen Teile eines Kanals sind verborgen und werden nie wieder angezeigt.

Details: `qhost help notifications`, `man qhost-notify`.
