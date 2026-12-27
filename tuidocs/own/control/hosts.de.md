---
title: Die Hosts
keywords: [Leitstelle, Hosts, erreichbar, nicht erreichbar, Host-Key, Auslastung, Alarme, Backup, Updates, Backup-Schlüssel, Gruppe, qrelay, Weg]
---
# Die Hosts

Die Liste hat eine Zeile je Host, mit dem diese Leitstelle gekoppelt ist: seinen Namen, seinen Zustand, die Version von qhost dort, die Auslastung, die gestörten Stacks, die Alarme des letzten Tages, das letzte Backup und die offenen Updates. "Nicht verfügbar" heißt, dass der Host eine ältere Version hat. Probleme erscheinen in der Warnfarbe.

- **erreichbar**: Die letzte Abfrage wurde beantwortet.
- **noch nicht abgefragt**: Seit dem Entsperren der Leitstelle ist keine Abfrage fertig geworden.
- **wartet auf Zulassung**: Der Host kam mit der Liste einer anderen Leitstelle und hat diese noch nicht zugelassen, siehe Gerät hinzufügen.
- **nicht erreichbar**, mit Ursache. Die Ansicht des Hosts nennt den nächsten Schritt.

Solange sie entsperrt ist, fragt die Leitstelle jeden Host alle 5 Minuten per SSH ab und stellt nur feste Lesefragen. Bevor sie sich anmeldet, vergleicht sie den Host-Key mit dem, der beim Koppeln gespeichert wurde. Weicht er ab, wird nichts gesendet.

- {enter} öffnet die Ansicht des markierten Hosts mit Messwerten, Stacks, Alarmen, Vorschlägen, Backup-Schlüsseln und der Kopplung.
- {reload} fragt die Hosts sofort ab. Die Liste bleibt dabei bedienbar.
- {search} filtert die Liste nach Host und Gruppe, {back} schließt die Ansicht oder löscht den Filter.
- {ctlmove} in der Ansicht eines Hosts zieht Stacks von ihm auf einen anderen Host um, {ctlmoves} listet die Umzüge, siehe Stacks umziehen.
- {ctlprofile} schickt ein Profil als Vorschlag an einen oder mehrere Hosts, siehe Ein Profil senden.
- {ctlgroup} setzt den Host in eine Gruppe, {rename} benennt eine Gruppe um. Eine Gruppe ordnet nur diese Liste, kein Host erfährt davon.
- {ctlroute} legt fest, wie der Host erreicht wird: direkt unter seiner Adresse, über qrelay oder beides. qrelay verbindet Rechner, die sich nicht erreichen, und sein Client muss auch auf diesem Rechner laufen. Ein falscher Host-Key beendet die Verbindung auf jedem Weg.
- {ctlshowkeys} zeigt die Backup-Schlüssel, die diese Leitstelle vom Host verwahrt, im Klartext, auch wenn der Host nicht erreichbar ist. Dafür sind sie da, nachdem ein Host verloren ging. Sie öffnen die Repositorys der Backup-Ziele, nicht aber deren Adresse oder Zugang: Sichere diese selbst.
