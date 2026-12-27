---
title: Mehrere Vorschläge entscheiden
keywords: [Vorschläge, mehrere, anhaken, freigeben, ablehnen, sudo]
---
# Mehrere Vorschläge entscheiden

Die Rückfrage nennt jeden angehakten Vorschlag. Ein ausgelassener steht mit Grund dabei: Er wurde seit dem Anhaken geändert, ist nicht mehr offen, ist ein freier Befehl oder seine Freigabe braucht deine Eingabe. Freie Befehle und Vorschläge mit Eingabe lassen sich zusammen nur ablehnen.

Die Zeile eines Vorschlags zeigt nicht seine volle Wirkung. Das tut nur seine eigene Ansicht.

- {yes} bestätigt. Ohne Root wird das sudo-Passwort einmal abgefragt.
- {no} bricht ab und ändert nichts.
- {up} und {down} blättern in der Liste.

Freigaben laufen nacheinander in der Reihenfolge der Liste, jede an den Stand beim Anhaken gebunden. Der erste Fehler hält den Rest an, der offen bleibt. Nur bei den Vorschlägen von Qatlas Host selbst nach einem Einbruchsverdacht gilt: Lehnt eine Schutzregel einen ab, laufen die übrigen von Qatlas Host trotzdem. Eine Änderung am Host, die auf die Bestätigung aus einer neuen Anmeldung wartet, hält ebenfalls an. Das Ergebnis nennt, was freigegeben, gescheitert, übersprungen und nicht versucht ist.

Details: `qhost help proposals`, `man qhost-proposal-approve`.
