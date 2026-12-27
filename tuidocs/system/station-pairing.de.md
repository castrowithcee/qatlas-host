---
title: Koppeln
keywords: [Koppeln, Token, einladen, Backup-Schlüssel, verwahren, Leitstelle, Ablauf, Einmal-Schlüssel, Host-Schlüssel, Schlüssel ersetzen, Schlüsseltausch]
---
# Koppeln

Das Koppeln verbindet zwei Hosts, ohne dass jemand einen Schlüssel tippt. Der Host, der geführt werden soll, erzeugt ein Token. Die Leitstelle fügt es einmal ein. Danach ist das Token wertlos.

Auf dem Host, der geführt werden soll, öffnet {new} die Einladung:

- Kennung: der Name der Leitstelle hier. Leer erzeugt eine.
- Rolle: Lesen, die Vorgabe, lässt die Leitstelle Zustand, Auslastung, Alarme, letztes Backup, offene Updates und die Stacks sehen und nichts ändern. Anfragen lässt sie dasselbe sehen und zusätzlich Änderungen vorschlagen: Updates einspielen, ein Rezept oder den Neustart eines Dienstes sowie Neustart, Update oder Deploy eines Stacks. Ausführen kann sie nur ein Admin auf diesem Host, in den Listen der Vorschläge.
- Freigabe: Jede Änderung freigeben, die Vorgabe, oder mit der Rolle anfragen Eigener Server, der alle Berechtigungen einschaltet. Die Rückfrage nennt sie und die Folge.
- Gültig für: etwa 30m oder 1h, höchstens 24h. Vorgabe ist 1h.
- Adresse: womit sich die Leitstelle verbindet. Leer nimmt die erste globale Adresse dieses Hosts.
- Backup-Schlüssel verwahren: Ja, die Vorgabe, lässt die Leitstelle eine Kopie des Schlüssels jedes Backup-Ziels dieses Hosts verwahren, so verschlüsselt, dass nur sie sie lesen kann. Geht dieser Host verloren, zeigt die Leitstelle die Schlüssel, und die Backups lassen sich wieder lesen. Zu den Zielen selbst bekommt sie keinen Zugang. Nein verwahrt keinen. Die Frage nennt die Wahl. Kopplungen von vor dieser Version verwahren keine Backup-Schlüssel: Entferne die Leitstelle unter Host > Leitstellen und lade sie neu ein.

{save} führt zur Frage mit dem genauen Befehl `sudo qhost control invite`. Nach {yes} erscheint das Token einmal. Kopiere es ganz, bevor du schließt, es erscheint nicht wieder.

Auf der Leitstelle öffnet {pair} ein verdecktes Feld. Füge dort das Token ein. Die Frage zeigt Adresse, Port, Host-Schlüssel und Endzeit, bevor `sudo qhost control redeem` läuft. Unter dem Token sind Person, Rechner und Dienst in qrelay optional: Sie nennen den Host in qrelay, wenn dieser Host ihn nicht direkt erreicht, und Nur über qrelay lässt die Adresse des Tokens weg (siehe Weg zum Host in Leitstelle). Danach zeigt das Ergebnis, was gekoppelt wurde und ob dieser Host die Backup-Schlüssel des anderen verwahrt.

Im Hintergrund:

- Das Token enthält Adresse, SSH-Port, Typ und Fingerabdruck des Host-Schlüssels, Kennung, Rolle, Endzeit und einen privaten Einmal-Schlüssel.
- Der Host trägt nur den öffentlichen Teil dieses Schlüssels in die Schlüsseldatei des Kontos der Rolle ein, `qhost-control` für lesen oder `qhost-control-propose` für anfragen, mit der Endzeit, die SSH durchsetzt, und einem Befehl, der nur einen dauerhaften Schlüssel anmelden kann.
- Die Leitstelle verbindet sich damit und nimmt nur einen Host mit genau dem Fingerabdruck aus dem Token an. Weicht er ab, bricht sie ab, bevor sie etwas sendet.
- Dann sendet sie den öffentlichen Teil ihres eigenen dauerhaften Schlüssels und einen zweiten öffentlichen Schlüssel, mit dem nur die Backup-Schlüssel verschlüsselt werden. Der zweite Schlüssel entsteht beim ersten Mal und bleibt, wenn der SSH-Schlüssel ersetzt wird. Der Host ersetzt die Einmal-Zeile durch die Zeile der Leitstelle. Das Token gilt nicht mehr.
- Das Token wird nirgends gespeichert und steht in keinem Protokoll. Ein verlorenes oder abgelaufenes Token ersetzt ein neues. Der Reiter Änderungen nimmt eine Einladung zurück.

## Schlüssel ersetzen

Auf der Leitstelle ersetzt {rekeystation} den Schlüssel dieses Hosts, ohne neu zu koppeln. Die Frage nennt, was passiert, und zeigt den genauen Befehl, `sudo qhost control rekey --confirm --output json`. Nach {yes} listet das Ergebnis die Hosts, die den neuen Schlüssel genommen haben, und zu jedem Host, der es nicht getan hat, Ursache und nächsten Schritt.

Im Hintergrund:

- Dieser Host erzeugt einen neuen Schlüssel und speichert ihn zuerst, den alten behält er. Dann meldet er sich bei jedem gekoppelten Host mit dem alten Schlüssel über die gewohnte Verbindung an und prüft den Host-Schlüssel gegen die Kopplung. Weicht er ab, wird nichts gesendet.
- Er sendet nur den öffentlichen Teil des neuen Schlüssels. Der Host ersetzt in der Zeile dieser Leitstelle den alten Schlüssel durch den neuen und ändert sonst nichts. Dieser Host meldet sich mit dem neuen Schlüssel an und bestätigt so den Tausch.
- Ein Host, der nicht erreicht wird, ablehnt oder keine klare Antwort gibt, bleibt offen und nimmt weiter den alten Schlüssel an. Die Leitstelle zeigt ihn in der Spalte Schlüsseltausch. Er wird beim nächsten Kontakt nachgezogen, solange der Zweckbereich control an ist, oder beim nächsten Tausch. Ein alter Schlüssel wird gelöscht, sobald ihn kein Host mehr hält.
- Beide Seiten halten jeden Tausch mit der Kennung der Leitstelle im Aktionslog fest, nie einen Schlüssel.

Bei Verlust des Schlüssels oder Verdacht auf fremde Hände hilft der Tausch nicht, denn wer den alten Schlüssel hat, könnte ihn ebenfalls tauschen. Entferne auf jedem Host diese Leitstelle unter Host > Leitstellen und koppele mit einem neuen Token neu.

Details: `qhost control invite --help`, `qhost control redeem --help`, `qhost control rekey --help`.
