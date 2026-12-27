---
title: Gerät hinzufügen
keywords: [Gerät hinzufügen, neues Gerät, zweites Gerät, Laptop, Liste der Hosts, wartet auf Zulassung, zulassen, vorschlagen, Schlüssel, Fingerabdruck, Token]
---
# Gerät hinzufügen

Eine zweite Leitstelle, auf einem Server oder auf deinem eigenen Rechner, braucht nicht von jedem Host ein Token. Eine schon gekoppelte gibt ihre Hosts und Gruppen weiter und bittet jeden Host, die neue zuzulassen. Jedes Gerät behält seinen eigenen Schlüssel, kein privater Schlüssel verlässt es, und jeder Host entscheidet selbst.

{ctldevice} führt durch drei Schritte auf den beiden Leitstellen. Die Texte, die du zwischen ihnen überträgst, enthalten kein Geheimnis. Vergleiche trotzdem die Namen und Schlüssel, die sie zeigen: Ein Text von jemand anderem bringt dessen Gerät herein.

1. **Auf dem neuen Gerät** fragt "ist neu: ihren Text erzeugen" nach einem Namen, unter dem die Hosts diese Leitstelle führen, und zeigt einen Text mit dem Namen und den öffentlichen Schlüsseln. {copy} kopiert ihn, wo das Terminal es zulässt, du kannst ihn auch markieren.
2. **Auf der gekoppelten Leitstelle** nimmt "ist gekoppelt: neues Gerät vorschlagen" diesen Text an und zeigt Namen und Schlüssel. Wähle die Rolle: Lesen sieht nur an, anfragen sendet auch Vorschläge. Dann siehst du, wie das Gerät auf jedem Host steht, und erst nach deiner Bestätigung bekommt jeder Host einmal einen Vorschlag. Danach erscheint die Liste für das neue Gerät.
3. **Auf dem neuen Gerät** nimmt "ist neu: Liste der Hosts übernehmen" diese Liste an, zeigt, was sie ändert, und fügt die Hosts hinzu. Ein schon gekoppelter Host wird nie geändert.

Auf jedem Host vergleicht ein Admin den Schlüssel und übernimmt den Vorschlag unter Übersicht > Vorschläge. Bis dahin steht der Host in der Liste mit **wartet auf Zulassung** und dem Stand, den die Liste zuletzt nannte, und seine Ansicht zeigt den nächsten Schritt. Die nächste Abfrage nach der Freigabe kommt durch. Ob ein offener Vorschlag abgelehnt wurde, sieht dieses Gerät nicht: Wiederhole für den jetzigen Stand die Schritte 2 und 3. Schritt 2 sendet nie einen Vorschlag doppelt.

Ein Host, der der gekoppelten Leitstelle nur die Rolle lesen gab oder eine frühere Version von Qatlas Host hat, nimmt das neue Gerät nur mit einem eigenen Token an: Erzeuge dort die Einladung und koppele das neue Gerät damit unter Host > Leitstellen.

Berechtigungen und verwahrte Backup-Schlüssel gehen nicht mit. Ein Host, der seine Backup-Schlüssel bei Leitstellen verwahrt, verschlüsselt sie für das neue Gerät neu. Um ein Gerät wieder zu entfernen, entferne seine Leitstelle auf jedem Host unter Host > Leitstellen. Die anderen Geräte bleiben.

Auf einem Host laufen die Schritte als `sudo qhost control device`, darum fragt sudo nach deinem Passwort.

Einzelheiten: `qhost control device --help`.
