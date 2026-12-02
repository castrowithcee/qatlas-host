---
title: Geheimnisse eines Stacks
keywords: [löschen, Wert, Name]
---
# Secrets eines Stacks

{new} öffnet ein Formular für ein Secret. {delete} öffnet die Liste der Secret-Namen des Stacks, und die Wahl eines Namens öffnet seine Frage. Das Feld Secrets listet nur Namen. Ein Wert wird nie wieder angezeigt.

- {next} und {prev} wechseln zwischen Name und Wert.
- Name: Ein Secret dieses Namens wird ersetzt. Wert: beim Tippen verborgen.
- {save} prüft beides und öffnet eine Frage. {yes} lässt den Dienst den Wert in der Secrets-Datei des Stacks ablegen. {no} oder {enter} bricht ab.
- {back} verwirft das Formular und fragt zuerst, wenn sich etwas geändert hat.
- In der Frage zum Löschen eines Secrets löscht {yes} es, und sein Wert lässt sich nicht wiederherstellen. {no} oder {enter} bricht ab.

Beide Änderungen gelten ab dem nächsten Deploy.
Ein Stack ohne Secrets bekommt stattdessen eine Meldung statt der Liste.

Details: `man qhost-stack-secret-set`, `man qhost-stack-secret-delete`.
