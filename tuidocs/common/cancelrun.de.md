---
title: Lauf abbrechen
keywords: [Abbrechen, Lauf, Rollback, Backup, cancelled]
---
# Lauf abbrechen

Diese Frage beendet den Lauf eines Stacks, der gerade läuft. Sie wird in Stacks, den Stack-Details und Läufe angeboten, und nur solange der Stack einen solchen Lauf hat.

- {yes} bricht den Lauf ab. Ohne root zeigt sie vorher den genauen sudo-Befehl.
- {no} bricht die Frage ab und lässt den Lauf in Ruhe.

Ein Lauf, der noch auf seine Reihe wartet oder die Datenverzeichnisse prüft oder die Images lädt, endet als fehlgeschlagen, und der Stack bleibt, wie er war. Ein Lauf, der den Stack schon gestoppt hat oder weiter war, wird wie nach jedem Fehler zurückgerollt: Die Daten kommen aus dem Backup des Laufs zurück, wo es eines gibt, und der Stack-Ordner geht auf seinen ausgerollten Stand zurück. Ein Rollback, der schon läuft, läuft immer bis zu seinem Ende, und die Taste meldet dann, dass sich der Lauf nicht abbrechen lässt.

Der Befehl kehrt sofort zurück. Der Lauf endet mit dem Grund cancelled, und Läufe zeigt sein Ergebnis. Starte den Stack mit deploy in Stacks wieder.

Details: `qhost help runs`, `man qhost-stack-cancel`.
