---
title: Vorgeschlagenes Profil
keywords: [Vorschlag, Profil, Control station, Leitstelle, Ebene, freigeben, abwählen, Administrator, SSH, Firewall, bestätigen, Ergebnis]
---
# Vorgeschlagenes Profil

Eine Control station kann ein Profil für eine Ebene dieses Hosts vorschlagen. Bis du es hier freigibst, wird nichts zugewiesen und nichts geändert. Über ein Profil wird immer einzeln entschieden, nie zusammen mit anderen Vorschlägen.

## Vorschlag

Das Blatt zeigt die Begründung, die Control station, den Zustand und das Profil im Wortlaut.

- {up} und {down} scrollen.
- {yes} vergleicht den Host mit sudo mit dem Profil. Das ändert nichts und führt zur Freigabe.
- {no}, {back} und {enter} schließen das Blatt.

## Freigabe

Das Blatt zeigt das Profil, was es an seiner Ebene ersetzt, das Soll des Hosts danach und jede Änderung mit ihren genauen Befehlen. Eine Änderung, die entscheidet, wer auf diesen Host kommt, ist rot markiert.

- {next} markiert die nächste Änderung und zeigt sie, shift+tab die vorige.
- {toggle} wählt die markierte Änderung ab oder wieder an, ein Klick auf ihre Zeile ebenso. Ist sie nicht zu sehen, zeigt der erste Druck sie nur.
- {up}, {down} und das Mausrad scrollen.
- {yes} weist das Profil zu und führt die angehakten Änderungen nacheinander aus, jede mit eigenem Eintrag unter Host > Änderungen. Legt eine davon einen Administrator an, fragt vorher ein Formular zweimal nach dem Startpasswort, danach folgt eine letzte Frage.
- {no}, {back} und {enter} brechen ab. Es ändert sich nichts.

SSH und Firewall kommen nach allem anderen. Eine Änderung, die ohne Bestätigung aus einer neuen Anmeldung zurückgenommen wird, läuft als letzte, und davon läuft nur eine: Die übrigen warten und tragen [-]. Die erste Änderung, die scheitert, beendet den Lauf, und was vorher lief, bleibt.
Sind der Vorschlag, ein Profil dieses Hosts oder eine Änderung nicht mehr, was du gesehen hast, läuft nichts. Das Blatt zeigt dann den neuen Stand und sagt das.

## Ergebnis

Das Blatt nennt für jede Änderung, ob sie angeglichen, gescheitert oder offen ist, mit dem Eintrag des Journals, der sie zurücknimmt. Eine Änderung mit Frist nennt den Befehl, der sie aus einer neuen Anmeldung bestätigt.

- {choose} öffnet Einstellungen > Profile. Die Seite vergleicht den Host neu und bietet an, was übrig ist.
- {no}, {back} und {enter} schließen das Blatt.

Die Control station erfährt nur, wie viele Änderungen angeglichen wurden und wie viele Abweichungen offen sind.

Details: `qhost help proposals`, `qhost help profiles`.
