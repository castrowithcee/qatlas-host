---
title: Updates
keywords: [Updates, Sicherheit, Pakete, apt, Neustart, zurückgehalten]
---
# Updates

Die Seite zeigt die Software-Updates, die dieser Host anbietet: jedes Paket mit der installierten und der neuen Version. Sicherheitsupdates stehen zuerst und sind markiert. Ein Paket, das die Paketverwaltung zurückhält, steht zuletzt als zurückgehalten mit Grund, weil es noch nicht eingespielt werden kann.

- {up} und {down} markieren ein Paket, {search} filtert die Liste. {back} löscht den Filter.
- {updatesrefresh} frischt die Paketliste auf: Die Paketverwaltung fragt ihre Quellen, welche Updates es gibt. Es wird nichts installiert.
- {updatesinstall} spielt alle Updates ein, {updatessecurity} nur die Sicherheitsupdates. Zurückgehaltene Pakete werden nie eingespielt.
- {reload} liest die Updates neu.

Jede Aktion fragt zuerst. Die Frage nennt die Pakete und die Folgen: Das Einspielen dauert Minuten, die bisherigen Versionen bleiben nicht erhalten, es lässt sich also nicht rückgängig machen, und aktualisierte Programme starten eventuell neu. {yes} übergibt das Terminal an `sudo qhost host apply`, das die Ausgabe der Paketverwaltung zeigt, während sie läuft. Läuft gerade ein anderes Update, wartet es bis zu 10 Minuten darauf. Danach liest die Seite neu. Jeder Lauf steht im Protokoll des Host-Dienstes.

Über der Liste steht, wann die Paketliste aufgefrischt wurde. Sie kennt nur Updates bis zu diesem Zeitpunkt.
Braucht der Host einen Neustart für bereits installierte Software, sagt die Seite es. Sie teilt es nur mit: Neu gestartet wird von hier nicht.
Auf einem System ohne apt sagt die Seite, dass Updates dort noch nicht unterstützt werden.

Details: `qhost help host-tui`, `qhost help host-admin`.
