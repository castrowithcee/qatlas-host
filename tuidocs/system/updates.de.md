---
title: Updates
keywords: [Updates, Sicherheit, Pakete, apt, Neustart, zurückgehalten, automatische Updates, unattended-upgrades]
---
# Updates

Die Seite zeigt die Software-Updates, die dieser Host anbietet: jedes Paket mit der installierten und der neuen Version. Sicherheitsupdates stehen zuerst und sind markiert. Ein Paket, das die Paketverwaltung zurückhält, steht zuletzt als zurückgehalten mit Grund, weil es noch nicht eingespielt werden kann.

- {up} und {down} markieren ein Paket, {search} filtert die Liste. {back} löscht den Filter.
- {edit} richtet die automatischen Updates ein oder übernimmt die, die das System schon ausführt. {reload} liest die Updates neu.

Über der Liste steht, wann die Paketliste aufgefrischt wurde. Sie kennt nur Updates bis zu diesem Zeitpunkt.
Braucht der Host einen Neustart für bereits installierte Software, sagt die Seite es. Sie teilt es nur mit: Updates werden von hier nicht eingespielt und der Host nicht neu gestartet.
Der Block Automatische Updates über der Liste zeigt, was gefunden wurde: von qhost eingerichtet, schon ohne qhost laufend (mit dem, was vorher eingestellt war), nicht eingerichtet oder ausgeschaltet. Er zeigt auch, wann sie starten: im Platz „Updates des Hosts“ des Zeitplans, nach dem Backup und dem Deployment.
{edit} öffnet ein Formular: alle Updates oder nur Sicherheitsupdates installieren, und den Host von selbst neu starten oder nicht. Der Neustart ist zuerst aus, weil er jeden Dienst und jeden Stack anhält und ein verspäteter Lauf das Fenster des Deployments treffen kann. Eine Rückfrage nennt die Dateien, die qhost schreibt, sagt, dass Dateien des Systems unverändert bleiben und dass ein fehlendes Paket installiert wird, und läuft erst nach deiner Bestätigung. Die Seite Änderungen macht die Einrichtung rückgängig.
Auf einem System ohne apt sagt die Seite, dass Updates dort noch nicht unterstützt werden.

Details: `qhost help host-tui`, `qhost help host-admin`.
